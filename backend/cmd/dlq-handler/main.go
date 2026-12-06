package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"voice-book-keeper/backend/internal/config"
	"voice-book-keeper/backend/internal/db"
	"voice-book-keeper/backend/internal/gemini"
	"voice-book-keeper/backend/internal/pubsub"
)

func main() {
	if err := config.CheckSecretFiles(os.Getenv, os.ReadFile); err != nil {
		log.Fatalf("%v", err)
	}
	cfg, err := config.LoadService(config.DLQHandler, config.WithSecretFiles(os.Getenv, os.ReadFile))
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
		log.Fatalf("dlq-handler: open db: %v", err)
	}
	defer pool.Close()

	hc := &http.Client{Timeout: 30 * time.Second}
	var psTokens pubsub.TokenSource
	psEndpoint := ""
	if cfg.PubSub.EmulatorHost != "" {
		psEndpoint = "http://" + cfg.PubSub.EmulatorHost
	} else {
		psTokens = gemini.NewCachedTokenSource(gemini.MetadataTokenSource{HTTP: hc}, time.Now)
	}
	ps := &pubsub.REST{
		Project:  cfg.PubSub.Project,
		Endpoint: psEndpoint,
		HTTP:     hc,
		Tokens:   psTokens,
	}

	h := &Handler{DB: pool, PubSub: ps, Now: time.Now}

	// Operator CLI: dlq-handler redrive --id <n> | --fingerprint <fp>
	if len(os.Args) > 1 && os.Args[1] == "redrive" {
		fs := flag.NewFlagSet("redrive", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		id := fs.Int64("id", 0, "failed_messages.id to redrive")
		fp := fs.String("fingerprint", "", "failed_messages.fingerprint to redrive")
		if err := fs.Parse(os.Args[2:]); err != nil {
			log.Fatalf("dlq-handler redrive: %v", err)
		}
		n, err := h.Redrive(ctx, *id, *fp)
		if err != nil {
			log.Fatalf("%v", err)
		}
		fmt.Printf("redriven: %d\n", n)
		return
	}

	// Daemon mode: consume all 7 DLQ subscriptions and serve /health.
	routes := DefaultRoutes(cfg.PubSub.TopicPrefix, os.Getenv)
	var wg sync.WaitGroup
	for _, rt := range routes {
		rt := rt
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := pubsub.Receive(ctx, ps, rt.Subscription, func(c context.Context, m pubsub.Message) error {
				return h.HandleMessage(c, rt, m)
			}, pubsub.ReceiveOptions{})
			if err != nil && !errors.Is(err, context.Canceled) {
				log.Printf("dlq-handler: consumer %s stopped: %v", rt.Subscription, err)
			}
		}()
	}

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           h.HTTPHandler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutCtx)
	}()

	log.Printf("dlq-handler listening on :%s (env=%s, subscriptions=%d)", cfg.Port, cfg.Env, len(routes))
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("dlq-handler: http: %v", err)
	}
	wg.Wait()
}
