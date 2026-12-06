package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"voice-book-keeper/backend/internal/auth"
	"voice-book-keeper/backend/internal/db"
	"voice-book-keeper/backend/internal/events"
	"voice-book-keeper/backend/internal/gcs"
)

var (
	idRe       = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:-]{0,127}$`)
	checksumRe = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// acceptedCodecs matches rest/create-upload.request.json and internal/events.
var acceptedCodecs = map[string]string{
	"audio/mpeg": ".mp3",
	"audio/mp4":  ".m4a",
	"audio/aac":  ".aac",
	"audio/wav":  ".wav",
	"audio/webm": ".webm",
	"audio/ogg":  ".ogg",
	"audio/flac": ".flac",
}

// AudioProber checks that uploaded bytes are a readable audio file for codec.
type AudioProber interface {
	Probe(ctx context.Context, data []byte, codec string) error
}

// DefaultAudioProber checks container magic/header bytes in pure Go (so distroless static
// containers with no shell/ffprobe work cleanly), and additionally runs ffprobe when present.
type DefaultAudioProber struct{}

func (DefaultAudioProber) Probe(ctx context.Context, data []byte, codec string) error {
	if !hasValidAudioHeader(data, codec) {
		return errors.New("unrecognized audio header")
	}
	if _, err := exec.LookPath("ffprobe"); err != nil {
		return nil // distroless static container: pure-Go header check succeeded
	}
	ext := acceptedCodecs[codec]
	if ext == "" {
		ext = ".bin"
	}
	tmp, err := os.CreateTemp("", "galla-probe-*"+ext)
	if err != nil {
		return fmt.Errorf("create probe temp file: %w", err)
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	_ = tmp.Close()
	out, err := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-select_streams", "a:0", "-show_entries", "stream=codec_type", "-of", "csv=p=0", name).Output()
	if err != nil || !strings.Contains(string(out), "audio") {
		return errors.New("ffprobe could not read audio stream")
	}
	return nil
}

// hasValidAudioHeader checks container magic bytes for every accepted codec.
func hasValidAudioHeader(b []byte, codec string) bool {
	if len(b) < 4 {
		return false
	}
	switch codec {
	case "audio/wav":
		return len(b) >= 12 && bytes.HasPrefix(b, []byte("RIFF")) && string(b[8:12]) == "WAVE"
	case "audio/mpeg":
		if bytes.HasPrefix(b, []byte("ID3")) {
			return true
		}
		// MPEG audio frame sync (11 set bits: 0xFF followed by 0xE0..0xFF, valid layer != 00).
		return b[0] == 0xFF && (b[1]&0xE0) == 0xE0 && (b[1]&0x06) != 0
	case "audio/mp4":
		return len(b) >= 8 && string(b[4:8]) == "ftyp"
	case "audio/aac":
		if bytes.HasPrefix(b, []byte("ADIF")) || (len(b) >= 8 && string(b[4:8]) == "ftyp") {
			return true
		}
		return b[0] == 0xFF && (b[1]&0xF0) == 0xF0
	case "audio/webm":
		return b[0] == 0x1A && b[1] == 0x45 && b[2] == 0xDF && b[3] == 0xA3
	case "audio/ogg":
		return bytes.HasPrefix(b, []byte("OggS"))
	case "audio/flac":
		return bytes.HasPrefix(b, []byte("fLaC"))
	default:
		return false
	}
}

func (s *Service) probeAudio(ctx context.Context, data []byte, codec string) error {
	if s.Prober != nil {
		return s.Prober.Probe(ctx, data, codec)
	}
	return DefaultAudioProber{}.Probe(ctx, data, codec)
}

type createUploadRequest struct {
	ShopID        string  `json:"shopId"`
	DeviceID      string  `json:"deviceId"`
	ChunkSeq      *int    `json:"chunkSeq"`
	ClientChunkID string  `json:"clientChunkId"`
	StartedAt     string  `json:"startedAt"`
	DurationSec   float64 `json:"durationSec"`
	SampleRate    int     `json:"sampleRate"`
	Codec         string  `json:"codec"`
	Checksum      string  `json:"checksum"`
	SizeBytes     int64   `json:"sizeBytes"`
}

type storedUpload struct {
	chunkID, object, codec, date string
	startedAt                    time.Time
	needsPublish                 bool
}

// findStoredUpload returns the persisted metadata even if a prior request retried for a
// different time. A RECEIVED row alone does not prove that the broker accepted its event.
func findStoredUpload(ctx context.Context, tx pgx.Tx, shopID, deviceID, checksum string) (*storedUpload, error) {
	var stored storedUpload
	err := tx.QueryRow(ctx, `
		SELECT c.id, c.storage_path, c.codec, to_char(c.shop_date, 'YYYY-MM-DD'), c.started_at,
		       c.status = 'RECEIVED' AND NOT EXISTS (
		           SELECT 1 FROM upload_intents u
		           WHERE u.shop_id = c.shop_id AND u.device_id = c.device_id
		             AND u.checksum = c.checksum AND u.object = c.storage_path
		             AND u.completed_at IS NOT NULL)
		FROM audio_chunks c
		WHERE c.shop_id = $1 AND c.device_id = $2 AND c.checksum = $3`, shopID, deviceID, checksum).
		Scan(&stored.chunkID, &stored.object, &stored.codec, &stored.date, &stored.startedAt, &stored.needsPublish)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &stored, err
}

// markUploadComplete follows publication. A failed marker write can cause a safe
// republication with the same event ID; it cannot leave an unqueued chunk acknowledged.
func (s *Service) markUploadComplete(ctx context.Context, shopID, deviceID, object, uploadID string, now time.Time) {
	_ = db.WithScope(ctx, s.DB, s.scope(shopID), func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			UPDATE upload_intents SET completed_at = $1
			WHERE shop_id = $2 AND device_id = $3 AND (object = $4 OR id = $5) AND completed_at IS NULL`,
			now, shopID, deviceID, object, uploadID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE devices SET last_seen_at = $1 WHERE shop_id = $2 AND id = $3`, now, shopID, deviceID)
		return err
	})
}

// handleCreateUpload serves POST /v1/uploads (ADR-008, contract r01/r02/r07/r08/r09).
func (s *Service) handleCreateUpload(w http.ResponseWriter, r *http.Request) {
	if cors(w, r) {
		return
	}
	if r.Method != http.MethodPost {
		restErr(w, http.StatusMethodNotAllowed, "BAD_REQUEST", "POST required")
		return
	}
	claims := s.authenticate(r.Context(), r)
	if claims == nil {
		restErr(w, http.StatusUnauthorized, "UNAUTHENTICATED", "login required")
		return
	}
	if claims.EffectiveRole() != auth.RoleOwner {
		restErr(w, http.StatusForbidden, "FORBIDDEN", "read-only account")
		return
	}

	var req createUploadRequest
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		restErr(w, http.StatusBadRequest, "BAD_REQUEST", "invalid JSON body")
		return
	}
	if dec.More() {
		restErr(w, http.StatusBadRequest, "BAD_REQUEST", "trailing JSON data")
		return
	}

	// Validate shop ownership first.
	if !idRe.MatchString(req.ShopID) {
		restErr(w, http.StatusBadRequest, "BAD_REQUEST", "invalid shopId")
		return
	}
	if req.ShopID != claims.ShopID {
		restErr(w, http.StatusForbidden, "FORBIDDEN", "shop mismatch")
		return
	}
	if req.SizeBytes > MaxUploadBytes {
		restErr(w, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", fmt.Sprintf("sizeBytes above %d", MaxUploadBytes))
		return
	}
	if req.SizeBytes < 1 {
		restErr(w, http.StatusBadRequest, "BAD_REQUEST", "sizeBytes must be >= 1")
		return
	}
	ext, ok := acceptedCodecs[req.Codec]
	if !ok {
		restErr(w, http.StatusUnsupportedMediaType, "UNSUPPORTED_CODEC", fmt.Sprintf("codec %s is not accepted", req.Codec))
		return
	}
	if !idRe.MatchString(req.DeviceID) || !idRe.MatchString(req.ClientChunkID) {
		restErr(w, http.StatusBadRequest, "BAD_REQUEST", "invalid deviceId or clientChunkId")
		return
	}
	if req.ChunkSeq == nil || *req.ChunkSeq < 0 {
		restErr(w, http.StatusBadRequest, "BAD_REQUEST", "chunkSeq must be >= 0")
		return
	}
	startedAt, err := time.Parse(time.RFC3339, req.StartedAt)
	if err != nil {
		restErr(w, http.StatusBadRequest, "BAD_REQUEST", "startedAt must be RFC3339")
		return
	}
	if math.IsNaN(req.DurationSec) || math.IsInf(req.DurationSec, 0) || req.DurationSec < 0.1 || req.DurationSec > 3600 {
		restErr(w, http.StatusBadRequest, "BAD_REQUEST", "durationSec must be 0.1..3600")
		return
	}
	if req.SampleRate < 8000 || req.SampleRate > 96000 {
		restErr(w, http.StatusBadRequest, "BAD_REQUEST", "sampleRate must be 8000..96000")
		return
	}
	if !checksumRe.MatchString(req.Checksum) {
		restErr(w, http.StatusBadRequest, "BAD_REQUEST", "checksum must be 64 lowercase hex chars")
		return
	}

	ctx := r.Context()
	now := s.now()
	expiresAt := now.Add(s.uploadTTL())
	var (
		duplicate  *storedUpload
		uploadID   string
		objectPath string
		deviceOK   bool
	)
	err = db.WithScope(ctx, s.DB, s.scope(claims.ShopID), func(tx pgx.Tx) error {
		var devStatus string
		if err := tx.QueryRow(ctx, `SELECT status FROM devices WHERE shop_id = $1 AND id = $2`, claims.ShopID, req.DeviceID).Scan(&devStatus); errors.Is(err, pgx.ErrNoRows) {
			return nil
		} else if err != nil {
			return err
		}
		if devStatus != "ACTIVE" {
			return nil
		}
		deviceOK = true

		duplicate, err = findStoredUpload(ctx, tx, claims.ShopID, req.DeviceID, req.Checksum)
		if err != nil || duplicate != nil {
			return err
		}

		var tz string
		if err := tx.QueryRow(ctx, `SELECT timezone FROM shops WHERE id = $1`, claims.ShopID).Scan(&tz); err != nil {
			return err
		}
		shopDate := startedAt.In(shopLocation(tz)).Format("2006-01-02")

		uploadID = randomID("upl-")
		chunkID := randomID("ch-")
		objectPath = fmt.Sprintf("audio/raw/%s/%s/%s%s", claims.ShopID, shopDate, chunkID, ext)

		// Upsert intent by (shop_id, device_id, client_chunk_id) so client retries refresh TTL.
		if _, err := tx.Exec(ctx, `
			INSERT INTO upload_intents
				(id, shop_id, device_id, chunk_seq, client_chunk_id, started_at, duration_sec, sample_rate, codec, checksum, size_bytes, object, expires_at, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
			ON CONFLICT (shop_id, device_id, client_chunk_id) DO UPDATE SET
				id = EXCLUDED.id,
				chunk_seq = EXCLUDED.chunk_seq,
				started_at = EXCLUDED.started_at,
				duration_sec = EXCLUDED.duration_sec,
				sample_rate = EXCLUDED.sample_rate,
				codec = EXCLUDED.codec,
				checksum = EXCLUDED.checksum,
				size_bytes = EXCLUDED.size_bytes,
				object = EXCLUDED.object,
				expires_at = EXCLUDED.expires_at,
				completed_at = NULL`,
			uploadID, claims.ShopID, req.DeviceID, *req.ChunkSeq, req.ClientChunkID,
			startedAt.UTC(), req.DurationSec, req.SampleRate, req.Codec, req.Checksum, req.SizeBytes,
			objectPath, expiresAt, now); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		restErr(w, http.StatusInternalServerError, "CONFLICT", "could not create upload intent")
		return
	}
	if !deviceOK {
		restErr(w, http.StatusForbidden, "FORBIDDEN", "device not registered to this shop")
		return
	}
	if duplicate != nil {
		if duplicate.needsPublish {
			if err := s.publishAudioUploaded(ctx, claims.ShopID, duplicate.chunkID, req.DeviceID,
				duplicate.date, duplicate.object, duplicate.codec, duplicate.startedAt.UTC()); err != nil {
				restErr(w, http.StatusBadGateway, "CONFLICT", "failed to publish upload event")
				return
			}
			s.markUploadComplete(ctx, claims.ShopID, req.DeviceID, duplicate.object, "", now)
		}
		jw(w, http.StatusOK, map[string]any{"duplicate": true, "chunkId": duplicate.chunkID})
		return
	}

	if s.Signer == nil {
		restErr(w, http.StatusServiceUnavailable, "CONFLICT", "upload signing not configured")
		return
	}
	lengthRange := fmt.Sprintf("%d,%d", req.SizeBytes, req.SizeBytes)
	signedURL, err := gcs.SignedURL(ctx, s.Signer, gcs.SignOptions{
		Method:  http.MethodPut,
		Bucket:  s.Bucket,
		Object:  objectPath,
		Expires: s.uploadTTL(),
		Headers: map[string]string{
			"Content-Type":                req.Codec,
			"x-goog-content-length-range": lengthRange,
		},
		Now:    now,
		Host:   s.SignHost,
		Scheme: s.SignScheme,
	})
	if err != nil {
		restErr(w, http.StatusInternalServerError, "CONFLICT", "could not sign upload URL")
		return
	}
	jw(w, http.StatusCreated, map[string]any{
		"uploadId": uploadID,
		"url":      signedURL,
		"method":   "PUT",
		"headers": map[string]string{
			"Content-Type":                req.Codec,
			"x-goog-content-length-range": lengthRange,
		},
		"expiresAt": expiresAt.Format(time.RFC3339),
	})
}

func (s *Service) handleUploadSubpath(w http.ResponseWriter, r *http.Request) {
	if cors(w, r) {
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, "/v1/uploads/")
	parts := strings.Split(rest, "/")
	if len(parts) != 2 || parts[1] != "complete" || !idRe.MatchString(parts[0]) {
		restErr(w, http.StatusNotFound, "NOT_FOUND", "unknown upload route")
		return
	}
	if r.Method != http.MethodPost {
		restErr(w, http.StatusMethodNotAllowed, "BAD_REQUEST", "POST required")
		return
	}
	s.handleCompleteUpload(w, r, parts[0])
}

// handleCompleteUpload serves POST /v1/uploads/{id}/complete (ADR-008, contract r03/r04/r05/r06).
func (s *Service) handleCompleteUpload(w http.ResponseWriter, r *http.Request, uploadID string) {
	ctx := r.Context()
	claims := s.authenticate(ctx, r)
	if claims == nil {
		restErr(w, http.StatusUnauthorized, "UNAUTHENTICATED", "login required")
		return
	}
	if claims.EffectiveRole() != auth.RoleOwner {
		restErr(w, http.StatusForbidden, "FORBIDDEN", "read-only account")
		return
	}

	type intentRow struct {
		ID            string
		DeviceID      string
		ChunkSeq      int
		ClientChunkID string
		StartedAt     time.Time
		DurationSec   float64
		SampleRate    int
		Codec         string
		Checksum      string
		SizeBytes     int64
		Object        string
		ExpiresAt     time.Time
		CompletedAt   *time.Time
		ShopTZ        string
	}
	var intent *intentRow
	var existingChunkID string
	err := db.WithScope(ctx, s.DB, s.scope(claims.ShopID), func(tx pgx.Tx) error {
		var row intentRow
		err := tx.QueryRow(ctx, `
			SELECT u.id, u.device_id, u.chunk_seq, u.client_chunk_id, u.started_at, u.duration_sec,
			       u.sample_rate, u.codec, u.checksum, u.size_bytes, u.object, u.expires_at, u.completed_at, s.timezone
			FROM upload_intents u
			JOIN shops s ON s.id = u.shop_id
			WHERE u.shop_id = $1 AND u.id = $2`, claims.ShopID, uploadID).
			Scan(&row.ID, &row.DeviceID, &row.ChunkSeq, &row.ClientChunkID, &row.StartedAt, &row.DurationSec,
				&row.SampleRate, &row.Codec, &row.Checksum, &row.SizeBytes, &row.Object, &row.ExpiresAt, &row.CompletedAt, &row.ShopTZ)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		intent = &row
		if row.CompletedAt != nil {
			_ = tx.QueryRow(ctx, `SELECT id FROM audio_chunks WHERE shop_id = $1 AND device_id = $2 AND checksum = $3 LIMIT 1`,
				claims.ShopID, row.DeviceID, row.Checksum).Scan(&existingChunkID)
		}
		return nil
	})
	if err != nil {
		restErr(w, http.StatusInternalServerError, "CONFLICT", "failed to load upload intent")
		return
	}
	if intent == nil {
		restErr(w, http.StatusNotFound, "NOT_FOUND", "upload intent not found")
		return
	}
	if intent.CompletedAt != nil && existingChunkID != "" {
		jw(w, http.StatusCreated, map[string]any{"chunkId": existingChunkID, "status": "RECEIVED"})
		return
	}
	if s.now().After(intent.ExpiresAt) {
		restErr(w, http.StatusGone, "EXPIRED", "upload expired; request a new one")
		return
	}

	// Stream object from GCS to compute SHA-256 and capture only the header in memory (avoid
	// buffering up to 50 MiB per concurrent upload inside a 256 MiB pod).
	rc, err := s.GCS.Open(ctx, intent.Object)
	if errors.Is(err, gcs.ErrNotExist) {
		restErr(w, http.StatusNotFound, "NOT_FOUND", "uploaded object not found")
		return
	}
	if err != nil {
		restErr(w, http.StatusBadGateway, "CONFLICT", "failed to read uploaded object")
		return
	}
	h := sha256.New()
	var headerBuf bytes.Buffer
	const headerCap = 64 << 10 // 64 KiB for header check
	buf := make([]byte, 32<<10)
	var totalRead int64
	for {
		n, rerr := rc.Read(buf)
		if n > 0 {
			totalRead += int64(n)
			if totalRead > MaxUploadBytes+1 {
				_ = rc.Close()
				_ = s.GCS.Delete(ctx, intent.Object)
				restErr(w, http.StatusConflict, "CHECKSUM_MISMATCH", "stored bytes do not match the checksum")
				return
			}
			_, _ = h.Write(buf[:n])
			if headerBuf.Len() < headerCap {
				take := headerCap - headerBuf.Len()
				if n < take {
					take = n
				}
				_, _ = headerBuf.Write(buf[:take])
			}
		}
		if errors.Is(rerr, io.EOF) {
			break
		}
		if rerr != nil {
			_ = rc.Close()
			restErr(w, http.StatusBadGateway, "CONFLICT", "failed to stream uploaded object")
			return
		}
	}
	_ = rc.Close()

	gotSum := hex.EncodeToString(h.Sum(nil))
	if totalRead != intent.SizeBytes || gotSum != intent.Checksum {
		_ = s.GCS.Delete(ctx, intent.Object)
		restErr(w, http.StatusConflict, "CHECKSUM_MISMATCH", "stored bytes do not match the checksum")
		return
	}

	// Probe audio header; move corrupt files to quarantine/ and answer 415 BAD_AUDIO.
	if err := s.probeAudio(ctx, headerBuf.Bytes(), intent.Codec); err != nil {
		qObj := "quarantine/" + strings.TrimPrefix(intent.Object, "audio/raw/")
		if qrc, oerr := s.GCS.Open(ctx, intent.Object); oerr == nil {
			qBytes, qerr := io.ReadAll(io.LimitReader(qrc, MaxUploadBytes))
			_ = qrc.Close()
			if qerr == nil {
				_ = s.GCS.Put(ctx, qObj, intent.Codec, qBytes)
			}
		}
		_ = s.GCS.Delete(ctx, intent.Object)
		restErr(w, http.StatusUnsupportedMediaType, "BAD_AUDIO", "not a readable audio file")
		return
	}

	shopDate := intent.StartedAt.In(shopLocation(intent.ShopTZ)).Format("2006-01-02")
	chunkID := chunkIDFromObject(intent.Object)
	now := s.now()

	var duplicate *storedUpload
	// Step 1: persist audio_chunks before publishing (record-service needs the row), leaving
	// upload_intents.completed_at NULL until Pub/Sub accepts audio.uploaded so retries re-publish.
	err = db.WithScope(ctx, s.DB, s.scope(claims.ShopID), func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			INSERT INTO audio_chunks
				(id, shop_id, device_id, chunk_seq, client_chunk_id, started_at, shop_date, duration_sec, sample_rate, codec, checksum, size_bytes, storage_path, status, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, 'RECEIVED', $14)
			ON CONFLICT (shop_id, device_id, checksum) DO NOTHING`,
			chunkID, claims.ShopID, intent.DeviceID, intent.ChunkSeq, intent.ClientChunkID,
			intent.StartedAt.UTC(), shopDate, intent.DurationSec, intent.SampleRate, intent.Codec,
			intent.Checksum, intent.SizeBytes, intent.Object, now)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			duplicate, err = findStoredUpload(ctx, tx, claims.ShopID, intent.DeviceID, intent.Checksum)
			if err != nil {
				return err
			}
			if duplicate == nil {
				return fmt.Errorf("conflicting audio chunk disappeared")
			}
		}
		return nil
	})
	if err != nil {
		restErr(w, http.StatusInternalServerError, "CONFLICT", "failed to store audio chunk")
		return
	}

	// Publish with the stored row's metadata if a concurrent request stored the same bytes.
	stored := storedUpload{chunkID: chunkID, object: intent.Object, codec: intent.Codec,
		date: shopDate, startedAt: intent.StartedAt, needsPublish: true}
	if duplicate != nil {
		stored = *duplicate
	}
	if stored.needsPublish {
		if err := s.publishAudioUploaded(ctx, claims.ShopID, stored.chunkID, intent.DeviceID,
			stored.date, stored.object, stored.codec, stored.startedAt.UTC()); err != nil {
			restErr(w, http.StatusBadGateway, "CONFLICT", "failed to publish upload event")
			return
		}
	}
	s.markUploadComplete(ctx, claims.ShopID, intent.DeviceID, stored.object, intent.ID, now)
	jw(w, http.StatusCreated, map[string]any{"chunkId": stored.chunkID, "status": "RECEIVED"})
}

// handleLegacyUpload serves legacy POST /api/upload/chunk (kept until P22; writes object to GCS,
// inserts audio_chunks, and publishes audio.uploaded).
func (s *Service) handleLegacyUpload(w http.ResponseWriter, r *http.Request) {
	if cors(w, r) {
		return
	}
	ctx := r.Context()
	claims := s.authenticate(ctx, r)
	if claims == nil {
		restErr(w, http.StatusUnauthorized, "UNAUTHENTICATED", "login required")
		return
	}
	if claims.EffectiveRole() != auth.RoleOwner {
		restErr(w, http.StatusForbidden, "FORBIDDEN", "read-only account")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, MaxUploadBytes+1<<20)
	if err := r.ParseMultipartForm(10 << 20); err != nil {
		restErr(w, http.StatusBadRequest, "BAD_REQUEST", "invalid multipart form")
		return
	}
	f, _, err := r.FormFile("file")
	if err != nil {
		restErr(w, http.StatusBadRequest, "BAD_REQUEST", "file required")
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, MaxUploadBytes+1))
	if err != nil {
		restErr(w, http.StatusBadRequest, "BAD_REQUEST", "read file failed")
		return
	}
	if len(data) == 0 {
		restErr(w, http.StatusBadRequest, "BAD_REQUEST", "empty file")
		return
	}
	if len(data) > MaxUploadBytes {
		restErr(w, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", fmt.Sprintf("sizeBytes above %d", MaxUploadBytes))
		return
	}
	codec := strings.TrimSpace(strings.Split(r.FormValue("codec"), ";")[0])
	ext, ok := acceptedCodecs[codec]
	if !ok {
		restErr(w, http.StatusUnsupportedMediaType, "UNSUPPORTED_CODEC", fmt.Sprintf("codec %s is not accepted", codec))
		return
	}
	sumArr := sha256.Sum256(data)
	sum := hex.EncodeToString(sumArr[:])
	if sum != r.FormValue("checksum") {
		restErr(w, http.StatusConflict, "CHECKSUM_MISMATCH", "sha256 mismatch")
		return
	}
	shopID := r.FormValue("shopId")
	devID := strings.TrimSpace(r.FormValue("deviceId"))
	if devID == "" || !idRe.MatchString(devID) {
		restErr(w, http.StatusBadRequest, "BAD_REQUEST", "valid deviceId required")
		return
	}
	if shopID != claims.ShopID {
		restErr(w, http.StatusForbidden, "FORBIDDEN", "shop mismatch")
		return
	}
	seq, err := strconv.Atoi(strings.TrimSpace(r.FormValue("chunkSeq")))
	if err != nil || seq < 0 {
		restErr(w, http.StatusBadRequest, "BAD_REQUEST", "chunkSeq must be an integer >= 0")
		return
	}
	startedAt, err := time.Parse(time.RFC3339, r.FormValue("startedAt"))
	if err != nil {
		restErr(w, http.StatusBadRequest, "BAD_REQUEST", "startedAt must be RFC3339")
		return
	}
	dur, err := strconv.ParseFloat(strings.TrimSpace(r.FormValue("durationSec")), 64)
	if err != nil || !(dur > 0) || math.IsInf(dur, 0) || math.IsNaN(dur) {
		restErr(w, http.StatusBadRequest, "BAD_REQUEST", "durationSec must be > 0")
		return
	}
	sr, _ := strconv.Atoi(r.FormValue("sampleRate"))
	if sr <= 0 {
		sr = 16000
	}
	clientChunkID := strings.TrimSpace(r.FormValue("clientChunkId"))

	shopDate := s.shopDateFor(ctx, shopID, startedAt)
	var dupID, dupStatus, dupObj string
	var conflict bool
	errDeviceOther := errors.New("device belongs to another shop or revoked")
	now := s.now()
	chunkID := randomID("ch-")
	objectPath := fmt.Sprintf("audio/raw/%s/%s/%s%s", shopID, shopDate, chunkID, ext)

	err = db.WithScope(ctx, s.DB, s.scope(shopID), func(tx pgx.Tx) error {
		// Ensure device exists and is ACTIVE in this shop (legacy endpoint auto-registers unknown
		// devices for caller's shop, rejects REVOKED devices, and rejects another shop's device ID).
		var devStatus string
		err := tx.QueryRow(ctx, `SELECT status FROM devices WHERE shop_id = $1 AND id = $2`, shopID, devID).Scan(&devStatus)
		if errors.Is(err, pgx.ErrNoRows) {
			if _, err := tx.Exec(ctx, `
				INSERT INTO devices (id, shop_id, label, type, status, created_at)
				VALUES ($1, $2, $3, 'MOBILE', 'ACTIVE', $4)`,
				devID, shopID, devID, now); err != nil {
				return errDeviceOther
			}
		} else if err != nil {
			return err
		} else if devStatus != "ACTIVE" {
			return errDeviceOther
		}
		// Check duplicate by checksum first, then seq conflict.
		if err := tx.QueryRow(ctx, `SELECT id, status, storage_path FROM audio_chunks WHERE shop_id = $1 AND device_id = $2 AND checksum = $3 LIMIT 1`,
			shopID, devID, sum).Scan(&dupID, &dupStatus, &dupObj); err == nil {
			return nil
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		var existingSum string
		if err := tx.QueryRow(ctx, `SELECT checksum FROM audio_chunks WHERE shop_id = $1 AND device_id = $2 AND shop_date = $3 AND chunk_seq = $4 LIMIT 1`,
			shopID, devID, shopDate, seq).Scan(&existingSum); err == nil {
			if existingSum != sum {
				conflict = true
				return nil
			}
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		return nil
	})
	if errors.Is(err, errDeviceOther) {
		restErr(w, http.StatusForbidden, "FORBIDDEN", "device mismatch or revoked")
		return
	}
	if err != nil {
		restErr(w, http.StatusInternalServerError, "CONFLICT", "upload check failed")
		return
	}
	if conflict {
		restErr(w, http.StatusConflict, "CONFLICT", "chunkSeq already used with different audio")
		return
	}
	if dupID != "" {
		// If the chunk is still in RECEIVED (e.g. a previous Pub/Sub publish failed), re-publish
		// idempotently so retries never strand a chunk.
		if dupStatus == "RECEIVED" && dupObj != "" {
			if err := s.publishAudioUploaded(ctx, shopID, dupID, devID, shopDate, dupObj, codec, startedAt.UTC()); err != nil {
				restErr(w, http.StatusBadGateway, "CONFLICT", "failed to publish upload event")
				return
			}
		}
		jw(w, http.StatusOK, map[string]any{"chunkId": dupID, "status": "RECEIVED", "chunkSeq": seq, "duplicate": true})
		return
	}

	if err := s.GCS.Put(ctx, objectPath, codec, data); err != nil {
		restErr(w, http.StatusBadGateway, "CONFLICT", "failed to store chunk")
		return
	}
	err = db.WithScope(ctx, s.DB, s.scope(shopID), func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO audio_chunks
				(id, shop_id, device_id, chunk_seq, client_chunk_id, started_at, shop_date, duration_sec, sample_rate, codec, checksum, size_bytes, storage_path, status, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, 'RECEIVED', $14)`,
			chunkID, shopID, devID, seq, clientChunkID, startedAt.UTC(), shopDate, dur, sr, codec, sum, int64(len(data)), objectPath, now); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE devices SET last_seen_at = $1 WHERE shop_id = $2 AND id = $3`, now, shopID, devID)
		return err
	})
	if err != nil {
		restErr(w, http.StatusInternalServerError, "CONFLICT", "failed to save chunk metadata")
		return
	}
	if err := s.publishAudioUploaded(ctx, shopID, chunkID, devID, shopDate, objectPath, codec, startedAt.UTC()); err != nil {
		restErr(w, http.StatusBadGateway, "CONFLICT", "failed to publish upload event")
		return
	}
	jw(w, http.StatusCreated, map[string]any{
		"chunkId":       chunkID,
		"status":        "RECEIVED",
		"chunkSeq":      seq,
		"clientChunkId": clientChunkID,
		"duplicate":     false,
	})
}

func (s *Service) publishAudioUploaded(ctx context.Context, shopID, chunkID, deviceID, shopDate, object, codec string, startedAt time.Time) error {
	if s.PubSub == nil {
		return errors.New("pubsub client not configured")
	}
	ev := events.AudioUploaded{
		Envelope: events.Envelope{
			SchemaVersion: events.SchemaVersion,
			MessageID:     "au-" + chunkID,
			ShopID:        shopID,
			OccurredAt:    s.now(),
		},
		ChunkID:   chunkID,
		DeviceID:  deviceID,
		ShopDate:  shopDate,
		Object:    object,
		Codec:     codec,
		StartedAt: startedAt,
	}
	payload, err := events.Encode(ev)
	if err != nil {
		return err
	}
	_, err = s.PubSub.Publish(ctx, s.topic(events.TopicAudioUploaded), payload, nil)
	return err
}

func chunkIDFromObject(object string) string {
	base := filepath.Base(object)
	if ext := filepath.Ext(base); ext != "" {
		base = strings.TrimSuffix(base, ext)
	}
	if idRe.MatchString(base) {
		return base
	}
	return randomID("ch-")
}
