package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"voice-book-keeper/backend/internal/audio"
	"voice-book-keeper/backend/internal/config"
	"voice-book-keeper/backend/internal/events"
	"voice-book-keeper/backend/internal/gcs"
	"voice-book-keeper/backend/internal/gemini"
	"voice-book-keeper/backend/internal/pubsub"
)

func main() {
	if err := config.CheckSecretFiles(os.Getenv, os.ReadFile); err != nil {
		log.Fatalf("%v", err)
	}
	cfg, err := config.LoadService(config.TranscriptService, config.WithSecretFiles(os.Getenv, os.ReadFile))
	if err != nil {
		log.Fatalf("%v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	hc := &http.Client{Timeout: 60 * time.Second}
	metaTok := gemini.NewCachedTokenSource(gemini.MetadataTokenSource{HTTP: hc}, time.Now)

	var psTokens pubsub.TokenSource
	psEndpoint := ""
	if cfg.PubSub.EmulatorHost != "" {
		psEndpoint = "http://" + cfg.PubSub.EmulatorHost
	} else {
		psTokens = metaTok
	}
	var gcsTokens gcs.TokenSource
	if cfg.Storage.Endpoint == "" {
		gcsTokens = metaTok
	}
	var gemTokens gemini.TokenSource = metaTok
	if cfg.Gemini.StaticToken != "" {
		gemTokens = gemini.StaticToken(cfg.Gemini.StaticToken)
	}

	ps := &pubsub.REST{
		Project:  cfg.PubSub.Project,
		Endpoint: psEndpoint,
		HTTP:     hc,
		Tokens:   psTokens,
	}
	st := &gcs.Client{
		Bucket:   cfg.Storage.Bucket,
		Endpoint: cfg.Storage.Endpoint,
		HTTP:     hc,
		Tokens:   gcsTokens,
	}
	gemClient := gemini.New(cfg.Gemini, gemini.WithTokenSource(gemTokens), gemini.WithHTTP(hc))

	labelModel := strings.TrimSpace(os.Getenv("LABEL_MODEL"))
	if labelModel == "" {
		labelModel = DefaultLabelModel
	}
	threshold := config.DefaultDecisionsThreshold
	if cfg.Decisions != nil && cfg.Decisions.Threshold > 0 {
		threshold = cfg.Decisions.Threshold
	}
	recordURL := strings.TrimSpace(os.Getenv("RECORD_SERVICE_URL"))
	if recordURL == "" {
		recordURL = "http://record-service:8080"
	}

	svc := &Service{
		GCS:         st,
		PubSub:      ps,
		Audio:       audio.Processor{},
		MaskTerms:   HTTPMaskTermsFetcher{BaseURL: recordURL, InternalToken: cfg.InternalToken, HTTP: hc},
		Labeler:     FlashLiteLabeler{Client: gemClient, Model: labelModel},
		Threshold:   threshold,
		Concurrency: 5,
		TopicPrefix: cfg.PubSub.TopicPrefix,
		Now:         time.Now,
	}

	sub := strings.TrimSpace(os.Getenv("TRANSCRIPT_SUBSCRIPTION"))
	if sub == "" {
		sub = cfg.PubSub.Topic(events.SubTranscript)
	}

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		if err := pubsub.Receive(ctx, ps, sub, svc.HandleTranscriptReady, pubsub.ReceiveOptions{}); err != nil && !errors.Is(err, context.Canceled) {
			log.Printf("transcript-service: consumer stopped: %v", err)
		}
	}()

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           svc.HTTPHandler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutCtx)
	}()

	log.Printf("transcript-service listening on :%s (env=%s model=%s threshold=%.2f)", cfg.Port, cfg.Env, labelModel, threshold)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("transcript-service: http: %v", err)
	}
	wg.Wait()
}
