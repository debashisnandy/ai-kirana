//go:build integration

package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"voice-book-keeper/backend/internal/db"
	"voice-book-keeper/backend/internal/events"
	"voice-book-keeper/backend/internal/pubsub"
)

func scratchPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	admin := os.Getenv("GALLA_TEST_DATABASE_URL")
	if admin == "" {
		t.Skip("GALLA_TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 4)
	rand.Read(b)
	name := "galla_dlq_" + hex.EncodeToString(b)
	if _, err := conn.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		conn.Exec(context.Background(), "DROP DATABASE "+name+" WITH (FORCE)")
		conn.Close(context.Background())
	})
	cfg, err := pgxpool.ParseConfig(admin)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.Database = name
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	return pool
}

func TestIntegration_DLQ_PoisonTemporaryAndOperatorRedrive(t *testing.T) {
	pool := scratchPool(t)
	ctx := context.Background()

	sum := strings.Repeat("c", 64)
	for _, q := range []string{
		`INSERT INTO shops (id, name) VALUES ('shop-a','Shop A')`,
		`INSERT INTO devices (id, shop_id) VALUES ('dev-a','shop-a')`,
		`INSERT INTO audio_chunks (id, shop_id, device_id, chunk_seq, started_at, shop_date, duration_sec, sample_rate, codec, checksum, size_bytes, storage_path, status)
		 VALUES ('ch-temp','shop-a','dev-a',0,now(),'2026-12-06',30,16000,'audio/mpeg','` + sum + `',10,'audio/raw/shop-a/2026-12-06/ch-temp.mp3','RECEIVED'),
		        ('ch-corrupt','shop-a','dev-a',1,now(),'2026-12-06',30,16000,'audio/mpeg','` + strings.Repeat("d", 64) + `',10,'audio/raw/shop-a/2026-12-06/ch-corrupt.mp3','RECEIVED')`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}

	ps := pubsub.NewFake()
	ps.Subscribe("voice", events.TopicAudioUploaded, events.DLQTopic("voice"), 5)

	h := &Handler{
		DB:      pool,
		PubSub:  ps,
		Role:    "galla_dlq",
		Backoff: func(context.Context, int) error { return nil },
	}
	voiceRoute := DefaultRoutes("", nil)[0]

	// 1. TEMPORARY error -> recorded in failed_messages, chunk marked FAILED_WAITING, auto-redriven once.
	tempPayload, _ := events.Encode(events.AudioUploaded{
		Envelope:  events.Envelope{SchemaVersion: 1, MessageID: "msg-temp", ShopID: "shop-a", OccurredAt: time.Now().UTC()},
		ChunkID:   "ch-temp",
		DeviceID:  "dev-a",
		Object:    "audio/raw/shop-a/2026-12-06/ch-temp.mp3",
		Codec:     "audio/mpeg",
		StartedAt: time.Now().UTC(),
		ShopDate:  "2026-12-06",
	})
	if err := h.HandleMessage(ctx, voiceRoute, pubsub.Message{
		ID:              "ps-temp",
		Data:            tempPayload,
		DeliveryAttempt: 5,
		Attributes:      map[string]string{"error_class": "TEMPORARY", "error_code": "GEMINI_503"},
	}); err != nil {
		t.Fatalf("HandleMessage temp: %v", err)
	}
	if ps.Pending("voice") != 1 {
		t.Fatalf("expected 1 auto-redriven message on voice, got %d", ps.Pending("voice"))
	}
	var status string
	var redrives int
	pool.QueryRow(ctx, `SELECT status, redrive_count FROM failed_messages WHERE message_key='msg-temp'`).Scan(&status, &redrives)
	if status != "REDRIVEN" || redrives != 1 {
		t.Fatalf("temp row: status=%q redrives=%d", status, redrives)
	}
	var chunkStatus string
	pool.QueryRow(ctx, `SELECT status FROM audio_chunks WHERE id='ch-temp'`).Scan(&chunkStatus)
	if chunkStatus != "FAILED_WAITING" {
		t.Fatalf("ch-temp status = %q, want FAILED_WAITING", chunkStatus)
	}

	// 2. CORRUPT error -> PERMANENT, chunk marked CORRUPT, NOT auto-redriven.
	corruptPayload, _ := events.Encode(events.AudioUploaded{
		Envelope:  events.Envelope{SchemaVersion: 1, MessageID: "msg-corrupt", ShopID: "shop-a", OccurredAt: time.Now().UTC()},
		ChunkID:   "ch-corrupt",
		DeviceID:  "dev-a",
		Object:    "audio/raw/shop-a/2026-12-06/ch-corrupt.mp3",
		Codec:     "audio/mpeg",
		StartedAt: time.Now().UTC(),
		ShopDate:  "2026-12-06",
	})
	if err := h.HandleMessage(ctx, voiceRoute, pubsub.Message{
		ID:              "ps-corrupt",
		Data:            corruptPayload,
		DeliveryAttempt: 5,
		Attributes:      map[string]string{"error_class": "PERMANENT", "error_code": "CORRUPT"},
	}); err != nil {
		t.Fatalf("HandleMessage corrupt: %v", err)
	}
	pool.QueryRow(ctx, `SELECT status FROM audio_chunks WHERE id='ch-corrupt'`).Scan(&chunkStatus)
	if chunkStatus != "CORRUPT" {
		t.Fatalf("ch-corrupt status = %q, want CORRUPT", chunkStatus)
	}

	// 3. UNKNOWN error -> stays OPEN (no auto-redrive), then operator CLI redrives by fingerprint!
	unkPayload, _ := events.Encode(events.AudioUploaded{
		Envelope:  events.Envelope{SchemaVersion: 1, MessageID: "msg-unk", ShopID: "shop-a", OccurredAt: time.Now().UTC()},
		ChunkID:   "ch-temp",
		DeviceID:  "dev-a",
		Object:    "audio/raw/shop-a/2026-12-06/ch-temp.mp3",
		Codec:     "audio/mpeg",
		StartedAt: time.Now().UTC(),
		ShopDate:  "2026-12-06",
	})
	if err := h.HandleMessage(ctx, voiceRoute, pubsub.Message{
		ID:              "ps-unk",
		Data:            unkPayload,
		DeliveryAttempt: 5,
		Attributes:      map[string]string{"error_class": "UNKNOWN", "error_code": "BUG_42"},
	}); err != nil {
		t.Fatalf("HandleMessage unk: %v", err)
	}
	var fp string
	pool.QueryRow(ctx, `SELECT fingerprint, status FROM failed_messages WHERE message_key='msg-unk'`).Scan(&fp, &status)
	if status != "OPEN" || fp == "" {
		t.Fatalf("unk row: status=%q fp=%q", status, fp)
	}

	n, err := h.Redrive(ctx, 0, fp)
	if err != nil || n != 1 {
		t.Fatalf("operator Redrive: n=%d err=%v", n, err)
	}
	if ps.Pending("voice") != 2 {
		t.Fatalf("expected 2 total redriven messages on voice, got %d", ps.Pending("voice"))
	}
	pool.QueryRow(ctx, `SELECT status, redrive_count FROM failed_messages WHERE message_key='msg-unk'`).Scan(&status, &redrives)
	if status != "REDRIVEN" || redrives != 1 {
		t.Fatalf("after operator redrive: status=%q redrives=%d", status, redrives)
	}
}
