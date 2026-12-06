package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"voice-book-keeper/backend/internal/auth"
	"voice-book-keeper/backend/internal/config"
	"voice-book-keeper/backend/internal/db"
	"voice-book-keeper/backend/internal/gcs"
	"voice-book-keeper/backend/internal/gemini"
	"voice-book-keeper/backend/internal/identity"
	"voice-book-keeper/backend/internal/pubsub"
)

func main() {
	if err := config.CheckSecretFiles(os.Getenv, os.ReadFile); err != nil {
		log.Fatalf("%v", err)
	}
	lookup := config.WithSecretFiles(os.Getenv, os.ReadFile)
	cfg, err := config.LoadService(config.APIGateway, lookup)
	if err != nil {
		log.Fatalf("%v", err)
	}
	gauth, err := config.LoadGatewayAuth(cfg, lookup)
	if err != nil {
		log.Fatalf("%v", err)
	}

	auth.Secret = []byte(gauth.JWTSecret)
	if cfg.Env == config.EnvStaging {
		// A staging session cannot authenticate on production or the Cloud Run fallback.
		mac := hmac.New(sha256.New, auth.Secret)
		_, _ = mac.Write([]byte("galla-api-gateway/staging"))
		auth.Secret = mac.Sum(nil)
	}
	if gauth.DevSecret {
		log.Print("WARNING: JWT_SECRET is a dev secret (set JWT_SECRET in staging/prod)")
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
		log.Fatalf("api-gateway: open db: %v", err)
	}
	defer pool.Close()

	hc := &http.Client{Timeout: 30 * time.Second}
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

	var signer gcs.Signer
	if cfg.Signing != nil && cfg.Signing.ServiceAccount != "" {
		signer = &gcs.IAMSigner{
			ServiceAccount: cfg.Signing.ServiceAccount,
			HTTP:           hc,
			Tokens:         metaTok,
		}
	}

	var verifier *identity.Verifier
	if gauth.Identity.ProjectID != "" {
		verifier = &identity.Verifier{
			ProjectID: gauth.Identity.ProjectID,
			Emulator:  gauth.Identity.EmulatorHost != "",
			Keys:      &identity.HTTPKeySource{HTTP: &http.Client{Timeout: 10 * time.Second}},
		}
	}

	gemBackend := "google"
	if cfg.Env == config.EnvLocal {
		gemBackend = "fake"
	}

	svc := &Service{
		DB:                   pool,
		GCS:                  st,
		Signer:               signer,
		PubSub:               ps,
		Identity:             verifier,
		Judge:                gauth.Judge,
		Agent:                gauth.Agent,
		Bucket:               cfg.Storage.Bucket,
		UploadURLTTL:         cfg.Signing.UploadURLTTL,
		AudioURLTTL:          cfg.Signing.AudioURLTTL,
		TopicPrefix:          cfg.PubSub.TopicPrefix,
		InternalToken:        cfg.InternalToken,
		RecordServiceURL:     gauth.RecordServiceURL,
		AnalysisServiceURL:   gauth.AnalysisServiceURL,
		HTTP:                 hc,
		Now:                  time.Now,
		GeminiBackend:        gemBackend,
		DecisionsMode:        "fallback",
		RequireImportedJudge: cfg.Env == config.EnvProd,
	}

	if judgeShop, err := svc.EnsureJudge(ctx); err != nil {
		log.Fatalf("api-gateway: judge account: %v", err)
	} else if judgeShop != "" {
		log.Printf("api-gateway: judge account ready for shop %s", judgeShop)
		if cfg.Env == config.EnvStaging && svc.Agent.ShopID == "staging-judge" {
			svc.Agent.ShopID = judgeShop
		}
	}
	if status, err := svc.EnsureAgent(ctx); err != nil {
		log.Fatalf("api-gateway: agent account: %v", err)
	} else {
		log.Printf("api-gateway: agent account: %s", status)
	}

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           svc.Routes(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutCtx)
	}()

	log.Printf("api-gateway listening on :%s (env=%s google-sign-in=%v emulator=%v)",
		cfg.Port, cfg.Env, verifier != nil, gauth.Identity.EmulatorHost != "")
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("api-gateway: http: %v", err)
	}
}
