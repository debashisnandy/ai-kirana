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

	"voice-book-keeper/backend/internal/config"
	"voice-book-keeper/backend/internal/db"
	"voice-book-keeper/backend/internal/events"
	"voice-book-keeper/backend/internal/gcs"
	"voice-book-keeper/backend/internal/gemini"
	"voice-book-keeper/backend/internal/pubsub"
)

func main() {
	if err := config.CheckSecretFiles(os.Getenv, os.ReadFile); err != nil {
		log.Fatalf("%v", err)
	}
	cfg, err := config.LoadService(config.RecordService, config.WithSecretFiles(os.Getenv, os.ReadFile))
	if err != nil {
		log.Fatalf("%v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := db.Open(ctx, db.Config{
		Host:     cfg.DB.Host,
		Port:     cfg.DB.Port,
		Name:     cfg.DB.Name,
		User:     cfg.DB.IAMUser,
		Password: cfg.DB.Password,
	})
	if err != nil {
		log.Fatalf("record-service: open db: %v", err)
	}
	defer pool.Close()

	hc := &http.Client{Timeout: 30 * time.Second}
	var psTokens pubsub.TokenSource
	var gcsTokens gcs.TokenSource
	psEndpoint := ""
	if cfg.PubSub.EmulatorHost != "" {
		psEndpoint = "http://" + cfg.PubSub.EmulatorHost
	} else {
		ts := gemini.NewCachedTokenSource(gemini.MetadataTokenSource{HTTP: hc}, time.Now)
		psTokens = ts
	}
	if cfg.Storage.Endpoint == "" {
		gcsTokens = gemini.NewCachedTokenSource(gemini.MetadataTokenSource{HTTP: hc}, time.Now)
	}

	ps := &pubsub.REST{
		Project:  cfg.PubSub.Project,
		Endpoint: psEndpoint,
		HTTP:     hc,
		Tokens:   psTokens,
	}
	store := &gcs.Client{
		Bucket:   cfg.Storage.Bucket,
		Endpoint: cfg.Storage.Endpoint,
		HTTP:     hc,
		Tokens:   gcsTokens,
	}

	svc := &Service{
		DB:            pool,
		GCS:           store,
		PubSub:        ps,
		TopicPrefix:   cfg.PubSub.TopicPrefix,
		InternalToken: cfg.InternalToken,
		Now:           time.Now,
	}

	subName := func(envKey, def string) string {
		if v := strings.TrimSpace(os.Getenv(envKey)); v != "" {
			return v
		}
		return cfg.PubSub.Topic(def)
	}

	subs := []struct {
		name    string
		handler pubsub.Handler
	}{
		{subName("RECORD_STATUS_SUBSCRIPTION", events.SubRecordStatus), svc.HandleTranscriptReady},
		{subName("RECORD_STATUS_CLEANED_SUBSCRIPTION", events.SubRecordStatus+"-cleaned"), svc.HandleTranscriptCleaned},
		{subName("RECORD_DAY_SUBSCRIPTION", events.SubRecordDay), svc.HandleDayClose},
		{subName("RECORD_SUBSCRIPTION", events.SubRecord), svc.HandleAnalysisReady},
	}

	var wg sync.WaitGroup
	for _, s := range subs {
		s := s
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := pubsub.Receive(ctx, ps, s.name, s.handler, pubsub.ReceiveOptions{}); err != nil && !errors.Is(err, context.Canceled) {
				log.Printf("record-service: consumer %s stopped: %v", s.name, err)
			}
		}()
	}

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           svc.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutCtx)
	}()

	log.Printf("record-service listening on :%s (env=%s)", cfg.Port, cfg.Env)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("record-service: http: %v", err)
	}
	wg.Wait()
}
