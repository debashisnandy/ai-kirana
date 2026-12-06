package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"voice-book-keeper/backend/internal/db"
	"voice-book-keeper/backend/internal/events"
	"voice-book-keeper/backend/internal/evidence"
	"voice-book-keeper/backend/internal/gcs"
	"voice-book-keeper/backend/internal/match"
	"voice-book-keeper/backend/internal/pubsub"
)

const serviceName = "record-service"

// ErrDayNotReady indicates some chunks for a shop day are still being transcribed or cleaned
// and the 30-minute wait window has not expired yet (ADR-015).
var ErrDayNotReady = errors.New("record-service: day chunks not all cleaned yet")

// Service implements record-service's event handlers and internal HTTP endpoints.
type Service struct {
	DB              db.Beginner
	GCS             gcs.Store
	PubSub          pubsub.Client
	TopicPrefix     string
	InternalToken   string
	Now             func() time.Time
	DayCloseTimeout time.Duration // default 30m (execution-plan P17)
	Role            string        // optional SET LOCAL ROLE for integration tests (e.g. "galla_record")
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now().UTC()
}

func (s *Service) dayCloseTimeout() time.Duration {
	if s.DayCloseTimeout > 0 {
		return s.DayCloseTimeout
	}
	return 30 * time.Minute
}

func (s *Service) topic(name string) string { return s.TopicPrefix + name }

func (s *Service) scope(shopID string) db.Scope {
	return db.Scope{ShopID: shopID, Role: s.Role}
}

// HandleTranscriptReady records the session and raw transcript status for a transcribed chunk.
func (s *Service) HandleTranscriptReady(ctx context.Context, m pubsub.Message) error {
	ev, err := events.Decode[events.TranscriptReady](m.Data)
	if err != nil {
		return fmt.Errorf("record-service: decode transcript.ready: %w", err)
	}
	msgKey := "transcript.ready:" + ev.MessageID
	return db.WithScope(ctx, s.DB, s.scope(ev.ShopID), func(tx pgx.Tx) error {
		ok, err := claimMessage(ctx, tx, msgKey, ev.ShopID)
		if err != nil || !ok {
			return err
		}
		var shopDate time.Time
		var deviceID string
		var startedAt time.Time
		err = tx.QueryRow(ctx, `SELECT shop_date, device_id, started_at FROM audio_chunks WHERE id = $1`, ev.ChunkID).
			Scan(&shopDate, &deviceID, &startedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("record-service: chunk %s not found", ev.ChunkID)
		}
		if err != nil {
			return err
		}
		langs := []string{}
		if ev.Language != "" {
			langs = append(langs, ev.Language)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO sessions (id, shop_id, shop_date, device_id, started_at, languages, raw_transcript_path, status)
			VALUES ($1, $2, $3, $4, $5, $6, $7, 'TRANSCRIBED')
			ON CONFLICT (id) DO UPDATE SET
				raw_transcript_path = EXCLUDED.raw_transcript_path,
				languages = CASE WHEN cardinality(sessions.languages) = 0 THEN EXCLUDED.languages ELSE sessions.languages END,
				status = CASE WHEN sessions.status IN ('CLEANED','ANALYSING','DONE') THEN sessions.status ELSE 'TRANSCRIBED' END`,
			ev.SessionID, ev.ShopID, shopDate, deviceID, startedAt, langs, ev.RawObject); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE audio_chunks
			SET session_id = $1,
			    status = CASE WHEN status = 'CLEANED' THEN status ELSE 'TRANSCRIBED' END
			WHERE id = $2`, ev.SessionID, ev.ChunkID); err != nil {
			return err
		}
		return refreshRunProgress(ctx, tx, ev.ShopID, shopDate)
	})
}

// HandleTranscriptCleaned marks a chunk and its session CLEANED with the clean transcript path.
func (s *Service) HandleTranscriptCleaned(ctx context.Context, m pubsub.Message) error {
	ev, err := events.Decode[events.TranscriptCleaned](m.Data)
	if err != nil {
		return fmt.Errorf("record-service: decode transcript.cleaned: %w", err)
	}
	msgKey := "transcript.cleaned:" + ev.MessageID
	return db.WithScope(ctx, s.DB, s.scope(ev.ShopID), func(tx pgx.Tx) error {
		ok, err := claimMessage(ctx, tx, msgKey, ev.ShopID)
		if err != nil || !ok {
			return err
		}
		var sessionID *string
		var shopDate time.Time
		err = tx.QueryRow(ctx, `SELECT session_id, shop_date FROM audio_chunks WHERE id = $1`, ev.ChunkID).
			Scan(&sessionID, &shopDate)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("record-service: chunk %s not found", ev.ChunkID)
		}
		if err != nil {
			return err
		}
		// The two status subscriptions deliver independently. Until transcript.ready
		// creates the session, roll back the claim so Pub/Sub can retry this event.
		if sessionID == nil || *sessionID == "" {
			return fmt.Errorf("record-service: session for chunk %s is not ready", ev.ChunkID)
		}
		if _, err := tx.Exec(ctx, `UPDATE audio_chunks SET status = 'CLEANED' WHERE id = $1`, ev.ChunkID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE sessions
			SET clean_transcript_path = $1,
			    status = CASE WHEN status IN ('ANALYSING','DONE') THEN status ELSE 'CLEANED' END
			WHERE id = $2`, ev.CleanObject, *sessionID); err != nil {
			return err
		}
		return refreshRunProgress(ctx, tx, ev.ShopID, shopDate)
	})
}

// HandleDayClose handles both owner-triggered ("Process now") and scheduled (00:05 IST) day.close
// events (ADR-015). For a scheduled close whose body is fixed, idempotency is keyed by Pub/Sub
// PublishTime rather than message_id (p16-dev.md).
func (s *Service) HandleDayClose(ctx context.Context, m pubsub.Message) error {
	ev, err := events.Decode[events.DayClose](m.Data)
	if err != nil {
		return fmt.Errorf("record-service: decode day.close: %w", err)
	}
	if ev.Kind == events.DayCloseScheduled {
		pubTime := m.PublishTime
		if pubTime.IsZero() {
			pubTime = s.now()
		}
		return s.handleScheduledDayClose(ctx, pubTime)
	}
	return s.handleOwnerDayClose(ctx, ev, m.PublishTime)
}

func (s *Service) handleScheduledDayClose(ctx context.Context, pubTime time.Time) error {
	schedKey := "day.close:scheduled:" + pubTime.UTC().Format("2006-01-02T15:04Z")
	type shopInfo struct {
		ID       string
		Timezone string
	}
	var shops []shopInfo
	err := db.WithScope(ctx, s.DB, db.Scope{AllShops: true, Role: s.Role}, func(tx pgx.Tx) error {
		var already bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM processed_messages WHERE service = $1 AND message_key = $2)`,
			serviceName, schedKey).Scan(&already); err != nil {
			return err
		}
		if already {
			return nil
		}
		rows, err := tx.Query(ctx, `SELECT id, timezone FROM shops ORDER BY id`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var si shopInfo
			if err := rows.Scan(&si.ID, &si.Timezone); err != nil {
				return err
			}
			shops = append(shops, si)
		}
		return rows.Err()
	})
	if err != nil {
		return err
	}
	if len(shops) == 0 {
		return nil
	}

	// Process each shop's yesterday in its own timezone.
	var pending bool
	for _, sh := range shops {
		loc := ShopLocation(sh.Timezone)
		yesterday := pubTime.In(loc).AddDate(0, 0, -1).Format("2006-01-02")
		runID := "run-sched-" + sh.ID + "-" + yesterday
		ev := events.DayClose{
			Envelope: events.Envelope{
				SchemaVersion: events.SchemaVersion,
				MessageID:     schedKey + ":" + sh.ID,
				ShopID:        sh.ID,
				OccurredAt:    pubTime,
			},
			Kind:  events.DayCloseOwner,
			Date:  yesterday,
			RunID: runID,
		}
		if err := s.handleOwnerDayClose(ctx, ev, pubTime); errors.Is(err, ErrDayNotReady) {
			pending = true
		} else if err != nil {
			return err
		}
	}
	if pending {
		return ErrDayNotReady
	}
	return db.WithScope(ctx, s.DB, db.Scope{AllShops: true, Role: s.Role}, func(tx pgx.Tx) error {
		_, err := claimMessage(ctx, tx, schedKey, events.AllShops)
		return err
	})
}

func (s *Service) handleOwnerDayClose(ctx context.Context, ev events.DayClose, pubTime time.Time) error {
	msgKey := "day.close:" + ev.MessageID
	var toPublish *events.DayReady
	waiting := false

	err := db.WithScope(ctx, s.DB, s.scope(ev.ShopID), func(tx pgx.Tx) error {
		var already bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM processed_messages WHERE service = $1 AND message_key = $2)`,
			serviceName, msgKey).Scan(&already); err != nil {
			return err
		}
		if already {
			return nil
		}

		// Determine start time of this run to enforce the 30-minute wait cap (ADR-015).
		refStart := ev.OccurredAt
		if !pubTime.IsZero() && pubTime.Before(refStart) {
			refStart = pubTime
		}
		var runStartedAt time.Time
		if err := tx.QueryRow(ctx, `SELECT started_at FROM processing_runs WHERE id = $1`, ev.RunID).Scan(&runStartedAt); err == nil {
			refStart = runStartedAt
		}

		rows, err := tx.Query(ctx, `
			SELECT c.id, c.status, COALESCE(s.clean_transcript_path, '')
			FROM audio_chunks c
			LEFT JOIN sessions s ON s.id = c.session_id
			WHERE c.shop_date = $1
			ORDER BY c.started_at ASC, c.chunk_seq ASC, c.id ASC`, ev.Date)
		if err != nil {
			return err
		}
		type chunkRow struct {
			ID        string
			Status    string
			CleanPath string
		}
		var chunks []chunkRow
		for rows.Next() {
			var cr chunkRow
			if err := rows.Scan(&cr.ID, &cr.Status, &cr.CleanPath); err != nil {
				rows.Close()
				return err
			}
			chunks = append(chunks, cr)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}

		if len(chunks) == 0 {
			_, _ = tx.Exec(ctx, `UPDATE processing_runs SET state = 'DONE', stage = 'DONE', finished_at = $1 WHERE id = $2`, s.now(), ev.RunID)
			_, err := claimMessage(ctx, tx, msgKey, ev.ShopID)
			return err
		}

		var unfinished []string
		var cleanObjects []string
		seenObj := map[string]bool{}
		for _, ch := range chunks {
			switch ch.Status {
			case "CLEANED":
				if ch.CleanPath != "" && !seenObj[ch.CleanPath] {
					seenObj[ch.CleanPath] = true
					cleanObjects = append(cleanObjects, ch.CleanPath)
				}
			case "FAILED_WAITING", "CORRUPT", "EXPIRED":
				// Terminal or already failed; do not block the cleaned chunks.
			default:
				unfinished = append(unfinished, ch.ID)
			}
		}

		if len(unfinished) > 0 {
			if s.now().Sub(refStart) < s.dayCloseTimeout() {
				waiting = true
				// The upload was accepted, and the transcription workers still owe this run
				// one or more transcripts. Preserve any cleaning progress already reported.
				_, err := tx.Exec(ctx, `
					UPDATE processing_runs SET stage = 'TRANSCRIBING'
					WHERE id = $1 AND state = 'RUNNING' AND stage = 'UPLOADED'`, ev.RunID)
				return err
			}
			// Past 30 minutes: mark missing chunks FAILED_WAITING and continue with cleaned ones.
			for _, cid := range unfinished {
				if _, err := tx.Exec(ctx, `UPDATE audio_chunks SET status = 'FAILED_WAITING' WHERE id = $1`, cid); err != nil {
					return err
				}
			}
		}

		if len(cleanObjects) == 0 {
			if _, err := tx.Exec(ctx, `
				UPDATE processing_runs SET state = 'FAILED_WAITING', stage = 'FAILED_WAITING', finished_at = $1 WHERE id = $2`,
				s.now(), ev.RunID); err != nil {
				return err
			}
			_, err := claimMessage(ctx, tx, msgKey, ev.ShopID)
			return err
		}

		if _, err := tx.Exec(ctx, `UPDATE processing_runs SET stage = 'ANALYSING' WHERE id = $1`, ev.RunID); err != nil {
			return err
		}
		if _, err := claimMessage(ctx, tx, msgKey, ev.ShopID); err != nil {
			return err
		}
		dr := events.DayReady{
			Envelope: events.Envelope{
				SchemaVersion: events.SchemaVersion,
				MessageID:     "dayready-" + ev.RunID,
				ShopID:        ev.ShopID,
				OccurredAt:    s.now(),
			},
			Date:         ev.Date,
			RunID:        ev.RunID,
			CleanObjects: cleanObjects,
		}
		toPublish = &dr
		return nil
	})
	if err != nil {
		return err
	}
	if waiting {
		return ErrDayNotReady
	}
	if toPublish != nil && s.PubSub != nil {
		payload, err := events.Encode(*toPublish)
		if err != nil {
			return err
		}
		if _, err := s.PubSub.Publish(ctx, s.topic(events.TopicDayReady), payload, nil); err != nil {
			return fmt.Errorf("record-service: publish day.ready: %w", err)
		}
	}
	return nil
}

// HandleAnalysisReady loads the analysis object and referenced clean transcripts from Cloud
// Storage, validates every proposal in code (ADR-021), matches customers in code (ADR-019),
// and persists records, heatmap, daily summary, reports, and run completion in ONE transaction.
func (s *Service) HandleAnalysisReady(ctx context.Context, m pubsub.Message) error {
	ev, err := events.Decode[events.AnalysisReady](m.Data)
	if err != nil {
		return fmt.Errorf("record-service: decode analysis.ready: %w", err)
	}

	// Analysis has finished. Report the storage phase while validating the analysis and
	// persisting its results. A replay cannot move a completed run back to STORING.
	if err := db.WithScope(ctx, s.DB, s.scope(ev.ShopID), func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			UPDATE processing_runs SET stage = 'STORING'
			WHERE id = $1 AND state = 'RUNNING' AND stage = 'ANALYSING'`, ev.RunID)
		return err
	}); err != nil {
		return err
	}

	// 1. Load and validate the analysis object from Cloud Storage.
	doc, err := s.loadAnalysis(ctx, ev.AnalysisObject)
	if err != nil {
		return err
	}
	if err := ValidateAnalysis(doc); err != nil {
		return err
	}

	// 2. Load every referenced clean transcript object (verifying each belongs to ev.ShopID).
	cleanTranscripts := make([]evidence.CleanTranscript, 0, len(doc.CleanObjects))
	for _, obj := range doc.CleanObjects {
		if !objectUnderShop(obj, ev.ShopID) {
			return fmt.Errorf("record-service: clean object does not belong to shop %s", ev.ShopID)
		}
		ct, err := s.loadCleanTranscript(ctx, obj)
		if err != nil {
			return err
		}
		cleanTranscripts = append(cleanTranscripts, ct)
	}
	lineIdx, err := evidence.BuildLineIndex(cleanTranscripts)
	if err != nil {
		return err
	}

	sessionIDs := collectSessionIDs(cleanTranscripts)
	msgKey := "analysis.ready:" + ev.MessageID

	// 3. Persist everything in ONE shop-scoped SQL transaction.
	return db.WithScope(ctx, s.DB, s.scope(ev.ShopID), func(tx pgx.Tx) error {
		ok, err := claimMessage(ctx, tx, msgKey, ev.ShopID)
		if err != nil || !ok {
			return err
		}

		// Load shop timezone and language.
		var tz, shopLang string
		if err := tx.QueryRow(ctx, `SELECT timezone, preferred_language FROM shops WHERE id = $1`, ev.ShopID).
			Scan(&tz, &shopLang); err != nil {
			return fmt.Errorf("load shop: %w", err)
		}
		loc := ShopLocation(tz)

		// Load existing customers with derived approved balances, usual items, and usual hours.
		customers, err := loadMatchCustomers(ctx, tx, loc)
		if err != nil {
			return err
		}

		// Preserve acted-on records and replace unreviewed rows for the affected sessions.
		actedKhata, err := loadActedKhata(ctx, tx, sessionIDs)
		if err != nil {
			return err
		}
		actedDemand, err := loadActedDemand(ctx, tx, sessionIDs)
		if err != nil {
			return err
		}
		if len(sessionIDs) > 0 {
			if _, err := tx.Exec(ctx, `DELETE FROM khata_entries WHERE session_id = ANY($1) AND status = 'PENDING'`, sessionIDs); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `DELETE FROM demand_signals WHERE session_id = ANY($1) AND status = 'OPEN'`, sessionIDs); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `DELETE FROM feedback_entries WHERE session_id = ANY($1) AND status = 'PENDING'`, sessionIDs); err != nil {
				return err
			}
		}

		now := s.now()

		// 4. Validate and store khata proposals (ADR-018, ADR-019, ADR-020, ADR-021).
		usedActed := map[string]bool{}
		insertedKhata := map[string]bool{}
		for _, pk := range doc.Khata {
			chk, err := evidence.CheckLines(lineIdx, pk.LineIDs, pk.Words)
			if err != nil {
				log.Printf("record-service: drop khata without valid evidence (shop=%s run=%s)", ev.ShopID, ev.RunID)
				continue
			}

			reasons := []string{}
			var amountPaise *int64
			if pk.Amount == nil {
				reasons = append(reasons, evidence.ReasonUnclearAmount)
			} else if !evidence.AmountInText(*pk.Amount, chk.Words) {
				reasons = append(reasons, evidence.ReasonUnclearAmount)
			} else {
				p := evidence.RupeesToPaise(*pk.Amount)
				amountPaise = &p
			}

			if !evidence.HasConfirmingLine(lineIdx, pk.ConfirmingLineID) {
				reasons = append(reasons, evidence.ReasonMissingConfirmingLine)
			}
			if evidence.NeedsReview(pk.Confidence) {
				reasons = append(reasons, evidence.ReasonLowConfidence)
			}

			recID := evidence.RecordID("khata", chk.SessionID, pk.Type, strings.ToLower(strings.TrimSpace(pk.SpokenName)), paiseKey(amountPaise), chk.Words)
			if isActedExact(actedKhata, usedActed, recID) {
				usedActed[recID] = true
				continue
			}
			if matchID := firstUnusedActedKhata(actedKhata, usedActed, pk.SpokenName, pk.Type, amountPaise); matchID != "" {
				usedActed[matchID] = true
				continue
			}
			if insertedKhata[recID] {
				continue
			}

			// Customer matching in code (ADR-019).
			hour := -1
			if !chk.ChunkStartedAt.IsZero() {
				_, hour, _ = HeatmapBucket(chk.ChunkStartedAt, chk.StartSec, loc)
			}
			itemNames := make([]string, 0, len(pk.Items))
			for _, it := range pk.Items {
				itemNames = append(itemNames, it.Name)
			}
			mres := match.Match(pk.SpokenName, customers, match.Hints{
				SpokenLabel: pk.SpokenLabel,
				AmountPaise: amountPaise,
				Type:        pk.Type,
				Items:       itemNames,
				Hour:        hour,
			})

			var customerID *string
			candsJSON := []byte("[]")
			switch mres.Outcome {
			case match.MatchNone:
				newCID := newRandID("cus")
				cleanName := strings.TrimSpace(pk.SpokenName)
				if _, err := tx.Exec(ctx, `INSERT INTO customers (id, shop_id, name) VALUES ($1, $2, $3)`, newCID, ev.ShopID, cleanName); err != nil {
					return fmt.Errorf("create customer: %w", err)
				}
				customers = append(customers, match.Customer{ID: newCID, Name: cleanName})
				customerID = &newCID
			case match.MatchOne:
				cid := mres.Customer.ID
				customerID = &cid
			case match.MatchAmbiguous:
				reasons = append(reasons, evidence.ReasonSameName)
				var merr error
				if candsJSON, merr = json.Marshal(mres.Candidates); merr != nil {
					return merr
				}
			}

			evJSON, err := json.Marshal(chk)
			if err != nil {
				return err
			}
			items := pk.Items
			if items == nil {
				items = []ProposedItem{}
			}
			itemsJSON, err := json.Marshal(items)
			if err != nil {
				return err
			}
			var confLine *string
			if strings.TrimSpace(pk.ConfirmingLineID) != "" {
				c := pk.ConfirmingLineID
				confLine = &c
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO khata_entries
					(id, shop_id, customer_id, spoken_name, session_id, run_id, type, items, amount_paise,
					 due_hint, evidence, confirming_line_id, confidence, review_reasons, candidates, status, created_at)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,'PENDING',$16)
				ON CONFLICT (id) DO NOTHING`,
				recID, ev.ShopID, customerID, strings.TrimSpace(pk.SpokenName), nullableStr(chk.SessionID),
				ev.RunID, pk.Type, itemsJSON, amountPaise, pk.DueHint, evJSON, confLine, pk.Confidence,
				reasons, candsJSON, now); err != nil {
				return fmt.Errorf("insert khata: %w", err)
			}
			insertedKhata[recID] = true
		}

		// 5. Validate and store demand proposals + update demand_heatmap (ADR-022).
		insertedDemand := map[string]bool{}
		for _, pd := range doc.Demand {
			chk, err := evidence.CheckLines(lineIdx, pd.LineIDs, pd.Words)
			if err != nil {
				continue
			}
			normItem := match.NormalizeItem(pd.ItemName)
			if normItem == "" {
				continue
			}
			if actedDemand[chk.SessionID+"\x00"+normItem] {
				continue
			}
			recID := evidence.RecordID("dem", chk.SessionID, normItem)
			if insertedDemand[recID] {
				continue
			}
			evJSON, err := json.Marshal(chk)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO demand_signals
					(id, shop_id, item_name, normalized_item, count, refused, session_id, evidence, confidence, needs_review, status, first_seen_at, last_seen_at)
				VALUES ($1,$2,$3,$4,1,$5,$6,$7,$8,$9,'OPEN',$10,$10)
				ON CONFLICT (id) DO NOTHING`,
				recID, ev.ShopID, strings.TrimSpace(pd.ItemName), normItem, pd.Refused,
				nullableStr(chk.SessionID), evJSON, pd.Confidence, evidence.NeedsReview(pd.Confidence), now); err != nil {
				return fmt.Errorf("insert demand: %w", err)
			}
			insertedDemand[recID] = true

			// Update heatmap buckets in shop timezone (both 'all' and ISO week).
			ts := chk.ChunkStartedAt
			if ts.IsZero() {
				if parsed, perr := time.ParseInLocation("2006-01-02", ev.Date, loc); perr == nil {
					ts = parsed
				} else {
					ts = now
				}
			}
			dow, hour, isoWeek := HeatmapBucket(ts, chk.StartSec, loc)
			refInc := 0
			if pd.Refused {
				refInc = 1
			}
			for _, period := range []string{"all", isoWeek} {
				if _, err := tx.Exec(ctx, `
					INSERT INTO demand_heatmap (shop_id, normalized_item, day_of_week, hour, period, requests, refused)
					VALUES ($1, $2, $3, $4, $5, 1, $6)
					ON CONFLICT (shop_id, normalized_item, day_of_week, hour, period) DO UPDATE SET
						requests = demand_heatmap.requests + 1,
						refused = demand_heatmap.refused + EXCLUDED.refused`,
					ev.ShopID, normItem, dow, hour, period, refInc); err != nil {
					return fmt.Errorf("upsert heatmap: %w", err)
				}
			}
		}

		// 6. Validate and store feedback proposals.
		insertedFb := map[string]bool{}
		for _, pf := range doc.Feedback {
			chk, err := evidence.CheckLines(lineIdx, pf.LineIDs, pf.Words)
			if err != nil {
				continue
			}
			recID := evidence.RecordID("fb", chk.SessionID, pf.Category, chk.Words)
			if insertedFb[recID] {
				continue
			}
			evJSON, err := json.Marshal(chk)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO feedback_entries
					(id, shop_id, category, sentiment, text, session_id, evidence, confidence, needs_review, status, created_at)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,'PENDING',$10)
				ON CONFLICT (id) DO NOTHING`,
				recID, ev.ShopID, pf.Category, pf.Sentiment, strings.TrimSpace(pf.Text),
				nullableStr(chk.SessionID), evJSON, pf.Confidence, evidence.NeedsReview(pf.Confidence), now); err != nil {
				return fmt.Errorf("insert feedback: %w", err)
			}
			insertedFb[recID] = true
		}

		// 7. Store daily summary text (ADR-025).
		if strings.TrimSpace(doc.SummaryText) != "" {
			lang := doc.SummaryLanguage
			if lang == "" {
				lang = shopLang
			}
			modelVer := ev.Models["analysis"]
			if modelVer == "" {
				for _, v := range ev.Models {
					modelVer = v
					break
				}
			}
			if modelVer == "" {
				modelVer = "unknown"
			}
			sumID := "sum-" + ev.ShopID + "-" + ev.Date
			if _, err := tx.Exec(ctx, `
				INSERT INTO daily_summaries (id, shop_id, shop_date, summary_text, language, key_facts, model_version, created_at)
				VALUES ($1, $2, $3, $4, $5, '{}'::jsonb, $6, $7)
				ON CONFLICT (shop_id, shop_date) DO UPDATE SET
					summary_text = EXCLUDED.summary_text,
					language = EXCLUDED.language,
					model_version = EXCLUDED.model_version`,
				sumID, ev.ShopID, ev.Date, strings.TrimSpace(doc.SummaryText), lang, modelVer, now); err != nil {
				return fmt.Errorf("upsert daily_summary: %w", err)
			}
		}

		// 8. Recompute reports and Improvement Score for DAY, WEEK, MONTH containing ev.Date (ADR-024/025).
		for _, period := range []string{"DAY", "WEEK", "MONTH"} {
			if err := upsertReport(ctx, tx, ev.ShopID, period, ev.Date, now); err != nil {
				return fmt.Errorf("upsert report %s: %w", period, err)
			}
		}

		// 9. Mark sessions DONE and processing_runs DONE.
		if len(sessionIDs) > 0 {
			if _, err := tx.Exec(ctx, `UPDATE sessions SET status = 'DONE' WHERE id = ANY($1)`, sessionIDs); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `
			UPDATE processing_runs
			SET state = 'DONE', stage = 'DONE', finished_at = $1
			WHERE id = $2`, now, ev.RunID); err != nil {
			return err
		}

		return nil
	})
}

func (s *Service) loadAnalysis(ctx context.Context, object string) (AnalysisDocument, error) {
	rc, err := s.GCS.Open(ctx, object)
	if err != nil {
		return AnalysisDocument{}, fmt.Errorf("record-service: open analysis %s: %w", object, err)
	}
	defer rc.Close()
	raw, err := io.ReadAll(io.LimitReader(rc, 32<<20))
	if err != nil {
		return AnalysisDocument{}, fmt.Errorf("record-service: read analysis: %w", err)
	}
	var doc AnalysisDocument
	if err := json.Unmarshal(raw, &doc); err != nil {
		return AnalysisDocument{}, fmt.Errorf("record-service: parse analysis json: %w", err)
	}
	return doc, nil
}

func (s *Service) loadCleanTranscript(ctx context.Context, object string) (evidence.CleanTranscript, error) {
	rc, err := s.GCS.Open(ctx, object)
	if err != nil {
		return evidence.CleanTranscript{}, fmt.Errorf("record-service: open clean transcript %s: %w", object, err)
	}
	defer rc.Close()
	raw, err := io.ReadAll(io.LimitReader(rc, 32<<20))
	if err != nil {
		return evidence.CleanTranscript{}, fmt.Errorf("record-service: read clean transcript: %w", err)
	}
	var ct evidence.CleanTranscript
	if err := json.Unmarshal(raw, &ct); err != nil {
		return evidence.CleanTranscript{}, fmt.Errorf("record-service: parse clean transcript: %w", err)
	}
	return ct, nil
}

func claimMessage(ctx context.Context, tx pgx.Tx, messageKey, shopID string) (bool, error) {
	tag, err := tx.Exec(ctx, `
		INSERT INTO processed_messages (service, message_key, shop_id)
		VALUES ($1, $2, $3)
		ON CONFLICT (service, message_key) DO NOTHING`,
		serviceName, messageKey, shopID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

func refreshRunProgress(ctx context.Context, tx pgx.Tx, shopID string, shopDate time.Time) error {
	rows, err := tx.Query(ctx, `SELECT status, count(*) FROM audio_chunks WHERE shop_date = $1 GROUP BY status`, shopDate)
	if err != nil {
		return err
	}
	counts := map[string]int{}
	for rows.Next() {
		var st string
		var n int
		if err := rows.Scan(&st, &n); err != nil {
			rows.Close()
			return err
		}
		counts[st] = n
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	stage := "UPLOADED"
	switch {
	case counts["TRANSCRIBING"] > 0:
		stage = "TRANSCRIBING"
	case counts["TRANSCRIBED"] > 0:
		stage = "CLEANING"
	case counts["CLEANED"] > 0:
		stage = "CLEANING"
	}
	b, _ := json.Marshal(counts)
	_, err = tx.Exec(ctx, `
		UPDATE processing_runs
		SET stage = CASE WHEN stage IN ('ANALYSING','STORING','DONE') OR $1 = 'UPLOADED' THEN stage ELSE $1 END,
		    counts = $2
		WHERE shop_date = $3 AND state = 'RUNNING'`, stage, b, shopDate)
	return err
}

func loadMatchCustomers(ctx context.Context, tx pgx.Tx, loc *time.Location) ([]match.Customer, error) {
	rows, err := tx.Query(ctx, `SELECT id, name, alternative_names FROM customers ORDER BY id`)
	if err != nil {
		return nil, err
	}
	byID := map[string]*match.Customer{}
	var out []*match.Customer
	for rows.Next() {
		var c match.Customer
		if err := rows.Scan(&c.ID, &c.Name, &c.AlternativeNames); err != nil {
			rows.Close()
			return nil, err
		}
		cp := c
		byID[cp.ID] = &cp
		out = append(out, &cp)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Derive open balances from APPROVED khata entries (ADR-020).
	kRows, err := tx.Query(ctx, `
		SELECT customer_id, type, amount_paise, COALESCE(paid_paise, 0), items, created_at
		FROM khata_entries
		WHERE status = 'APPROVED' AND customer_id IS NOT NULL AND amount_paise IS NOT NULL`)
	if err != nil {
		return nil, err
	}
	for kRows.Next() {
		var cid, typ string
		var amt, paid int64
		var itemsRaw []byte
		var createdAt time.Time
		if err := kRows.Scan(&cid, &typ, &amt, &paid, &itemsRaw, &createdAt); err != nil {
			kRows.Close()
			return nil, err
		}
		c := byID[cid]
		if c == nil {
			continue
		}
		if typ == "PAYMENT" {
			c.BalancePaise -= amt
		} else {
			c.BalancePaise += amt - paid
		}
		c.UsualHours = append(c.UsualHours, createdAt.In(loc).Hour())
		var items []ProposedItem
		if json.Unmarshal(itemsRaw, &items) == nil {
			for _, it := range items {
				if it.Name != "" {
					c.UsualItems = append(c.UsualItems, it.Name)
				}
			}
		}
	}
	kRows.Close()
	if err := kRows.Err(); err != nil {
		return nil, err
	}

	res := make([]match.Customer, 0, len(out))
	for _, c := range out {
		res = append(res, *c)
	}
	return res, nil
}

type actedKhataRow struct {
	ID          string
	SpokenName  string
	Type        string
	AmountPaise *int64
}

func loadActedKhata(ctx context.Context, tx pgx.Tx, sessionIDs []string) ([]actedKhataRow, error) {
	if len(sessionIDs) == 0 {
		return nil, nil
	}
	rows, err := tx.Query(ctx, `
		SELECT id, spoken_name, type, amount_paise
		FROM khata_entries
		WHERE session_id = ANY($1) AND status IN ('APPROVED', 'REJECTED')
		ORDER BY id`, sessionIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []actedKhataRow
	for rows.Next() {
		var r actedKhataRow
		if err := rows.Scan(&r.ID, &r.SpokenName, &r.Type, &r.AmountPaise); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func isActedExact(acted []actedKhataRow, used map[string]bool, id string) bool {
	if used[id] {
		return false
	}
	for _, a := range acted {
		if a.ID == id {
			return true
		}
	}
	return false
}

func firstUnusedActedKhata(acted []actedKhataRow, used map[string]bool, spokenName, typ string, amountPaise *int64) string {
	wantNorm := match.Normalize(spokenName)
	wantAmt := paiseKey(amountPaise)
	for _, old := range acted {
		if used[old.ID] {
			continue
		}
		if match.Normalize(old.SpokenName) == wantNorm && old.Type == typ && paiseKey(old.AmountPaise) == wantAmt {
			return old.ID
		}
	}
	return ""
}

func loadActedDemand(ctx context.Context, tx pgx.Tx, sessionIDs []string) (map[string]bool, error) {
	out := map[string]bool{}
	if len(sessionIDs) == 0 {
		return out, nil
	}
	rows, err := tx.Query(ctx, `
		SELECT COALESCE(session_id, ''), normalized_item
		FROM demand_signals
		WHERE session_id = ANY($1) AND status IN ('FULFILLED', 'DISMISSED')`, sessionIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var sid, item string
		if err := rows.Scan(&sid, &item); err != nil {
			return nil, err
		}
		out[sid+"\x00"+item] = true
	}
	return out, rows.Err()
}

func upsertReport(ctx context.Context, tx pgx.Tx, shopID, period, date string, now time.Time) error {
	start, end := PeriodWindow(period, date)

	var khata []ReportKhata
	kRows, err := tx.Query(ctx, `
		SELECT k.type, k.amount_paise, COALESCE(k.paid_paise, 0)
		FROM khata_entries k
		LEFT JOIN sessions s ON s.id = k.session_id
		WHERE k.status = 'APPROVED' AND k.amount_paise IS NOT NULL
		  AND COALESCE(s.shop_date, k.created_at::date) BETWEEN $1::date AND $2::date`, start, end)
	if err != nil {
		return err
	}
	for kRows.Next() {
		var r ReportKhata
		if err := kRows.Scan(&r.Type, &r.AmountPaise, &r.PaidPaise); err != nil {
			kRows.Close()
			return err
		}
		khata = append(khata, r)
	}
	kRows.Close()
	if err := kRows.Err(); err != nil {
		return err
	}

	var demand []ReportDemand
	dRows, err := tx.Query(ctx, `
		SELECT d.item_name, d.status, d.count, d.refused
		FROM demand_signals d
		LEFT JOIN sessions s ON s.id = d.session_id
		WHERE d.status <> 'DISMISSED'
		  AND COALESCE(s.shop_date, d.first_seen_at::date) BETWEEN $1::date AND $2::date`, start, end)
	if err != nil {
		return err
	}
	for dRows.Next() {
		var r ReportDemand
		if err := dRows.Scan(&r.ItemName, &r.Status, &r.Count, &r.Refused); err != nil {
			dRows.Close()
			return err
		}
		demand = append(demand, r)
	}
	dRows.Close()
	if err := dRows.Err(); err != nil {
		return err
	}

	var feedback []ReportFeedback
	fRows, err := tx.Query(ctx, `
		SELECT f.sentiment, f.text
		FROM feedback_entries f
		LEFT JOIN sessions s ON s.id = f.session_id
		WHERE f.status <> 'REJECTED'
		  AND COALESCE(s.shop_date, f.created_at::date) BETWEEN $1::date AND $2::date`, start, end)
	if err != nil {
		return err
	}
	for fRows.Next() {
		var r ReportFeedback
		if err := fRows.Scan(&r.Sentiment, &r.Text); err != nil {
			fRows.Close()
			return err
		}
		feedback = append(feedback, r)
	}
	fRows.Close()
	if err := fRows.Err(); err != nil {
		return err
	}

	rep := ComputeReport(khata, demand, feedback)
	dataJSON, err := json.Marshal(rep.Data)
	if err != nil {
		return err
	}
	bdJSON, err := json.Marshal(rep.ScoreBreakdown)
	if err != nil {
		return err
	}
	repID := "report-" + shopID + "-" + period + "-" + start
	_, err = tx.Exec(ctx, `
		INSERT INTO reports (id, shop_id, period, period_start, period_end, data, estimated, improvement_score, score_breakdown, generated_at)
		VALUES ($1, $2, $3, $4::date, $5::date, $6, true, $7, $8, $9)
		ON CONFLICT (shop_id, period, period_start) DO UPDATE SET
			period_end = EXCLUDED.period_end,
			data = EXCLUDED.data,
			estimated = true,
			improvement_score = EXCLUDED.improvement_score,
			score_breakdown = EXCLUDED.score_breakdown,
			generated_at = EXCLUDED.generated_at`,
		repID, shopID, period, start, end, dataJSON, rep.ImprovementScore, bdJSON, now)
	return err
}

func collectSessionIDs(ts []evidence.CleanTranscript) []string {
	seen := map[string]bool{}
	var out []string
	for _, t := range ts {
		if t.SessionID != "" && !seen[t.SessionID] {
			seen[t.SessionID] = true
			out = append(out, t.SessionID)
		}
	}
	sort.Strings(out)
	return out
}

func objectUnderShop(obj, shopID string) bool {
	if strings.Contains(obj, "..") {
		return false
	}
	parts := strings.Split(obj, "/")
	shopAt := 2
	if len(parts) > 0 && (parts[0] == "analysis" || parts[0] == "quarantine") {
		shopAt = 1
	}
	return len(parts) > shopAt && parts[shopAt] == shopID
}

func paiseKey(p *int64) string {
	if p == nil {
		return "null"
	}
	return strconv.FormatInt(*p, 10)
}

func nullableStr(s string) *string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return &s
}
