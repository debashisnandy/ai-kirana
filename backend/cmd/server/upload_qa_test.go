package main

// QA gate P1 (qa/p1/test-plan.md v2): chunk upload, contract call 03 (§5, §11.2 rule 6).

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const qaStarted = "2026-12-01T10:00:00+05:30"

// qaAudioFiles lists every file stored under DATA_DIR/audio.
func qaAudioFiles(t *testing.T, app *App) []string {
	t.Helper()
	var out []string
	_ = filepath.Walk(filepath.Join(app.DataDir, "audio"), func(p string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			out = append(out, p)
		}
		return nil
	})
	return out
}

func qaChunkCount(app *App) int {
	app.S.Mu.Lock()
	defer app.S.Mu.Unlock()
	return len(app.S.Chunks)
}

// qaErrShape: §5.4 error body {"error":{"code","message"}}.
func qaErrShape(out map[string]any, code string) bool {
	m, _ := dig(out, "error", "message").(string)
	return dig(out, "error", "code") == code && m != ""
}

// P1-UP-D01: valid upload → 201 with the documented body; the file is byte-identical at
// DATA_DIR/audio/<shop>/<date>/<chunkId>.<ext>.
func TestQA_Upload_StoresChunk(t *testing.T) {
	app, api, _ := qaApp(t)
	file := []byte("FIXTURE:hi-credit-suresh")
	code, out := qaUpload(t, api.URL, qaToken("shop-1"), qaFields("shop-1", "device-1", 0, qaStarted, file), file, false)
	if code != 201 || out["status"] != "RECEIVED" || out["chunkSeq"] != 0.0 || out["clientChunkId"] != "c-0" || out["duplicate"] != false {
		t.Fatalf("upload: %d %v", code, out)
	}
	id, _ := out["chunkId"].(string)
	p := filepath.Join(app.DataDir, "audio", "shop-1", "2026-12-01", id+".webm")
	got, err := os.ReadFile(p)
	if err != nil || !bytes.Equal(got, file) {
		t.Fatalf("stored file %s: %v (bytes equal=%v)", p, err, bytes.Equal(got, file))
	}
}

// P1-UP-D02: the same chunk again → 200 duplicate:true with the same chunkId, no new row.
func TestQA_Upload_SameChunkIsDuplicate(t *testing.T) {
	app, api, _ := qaApp(t)
	file := []byte("FIXTURE:hi-credit-suresh")
	id := qaMustUpload(t, api.URL, 0, qaStarted, file)
	code, out := qaUpload(t, api.URL, qaToken("shop-1"), qaFields("shop-1", "device-1", 0, qaStarted, file), file, false)
	if code != 200 || out["duplicate"] != true || out["chunkId"] != id {
		t.Fatalf("re-upload: %d %v, want 200 duplicate with chunkId %s", code, out, id)
	}
	if n := qaChunkCount(app); n != 1 {
		t.Fatalf("chunks = %d, want 1", n)
	}
}

// P1-UP-D03: same bytes under another seq (same device/day) → duplicate of the seq-0 chunk
// (§5.3 "or same checksum for that device/day"); one row, one file.
func TestQA_Upload_SameChecksumOtherSeqIsDuplicate(t *testing.T) {
	app, api, _ := qaApp(t)
	file := []byte("FIXTURE:hi-credit-suresh")
	id := qaMustUpload(t, api.URL, 0, qaStarted, file)
	code, out := qaUpload(t, api.URL, qaToken("shop-1"), qaFields("shop-1", "device-1", 1, qaStarted, file), file, false)
	if code != 200 || out["duplicate"] != true || out["chunkId"] != id {
		t.Fatalf("same bytes seq 1: %d %v, want 200 duplicate of %s", code, out, id)
	}
	if n, f := qaChunkCount(app), len(qaAudioFiles(t, app)); n != 1 || f != 1 {
		t.Fatalf("rows=%d files=%d, want 1/1", n, f)
	}
}

// P1-UP-N01: checksum problems are never acknowledged; nothing is stored.
func TestQA_Upload_ChecksumProblems(t *testing.T) {
	app, api, _ := qaApp(t)
	file := []byte("FIXTURE:hi-credit-suresh")
	rows := []struct {
		name  string
		sum   *string
		codes []int
	}{
		{"upper-case hex", ptr(strings.ToUpper(Checksum(file))), []int{409}},
		{"other bytes", ptr(Checksum([]byte("other"))), []int{409}},
		{"empty", ptr(""), []int{400, 409}},
		{"missing", nil, []int{400, 409}},
	}
	for _, r := range rows {
		f := qaFields("shop-1", "device-1", 0, qaStarted, file)
		if r.sum == nil {
			delete(f, "checksum")
		} else {
			f["checksum"] = *r.sum
		}
		code, out := qaUpload(t, api.URL, qaToken("shop-1"), f, file, false)
		if !inInts(code, r.codes) {
			t.Errorf("%s: %d %v, want %v", r.name, code, out, r.codes)
		}
	}
	if n, f := qaChunkCount(app), len(qaAudioFiles(t, app)); n != 0 || f != 0 {
		t.Fatalf("stored after rejected uploads: rows=%d files=%d", n, f)
	}
	if l := qaList(qaGQL(t, api.URL, qaToken("shop-1"), `query($shopId: ID!, $date: Date!){ chunks(shopId: $shopId, date: $date){ id } }`, map[string]any{"shopId": "shop-1", "date": "2026-12-01"}), "chunks"); len(l) != 0 {
		t.Fatalf("chunks query = %v", l)
	}
}

func ptr(s string) *string { return &s }
func inInts(v int, l []int) bool {
	for _, x := range l {
		if v == x {
			return true
		}
	}
	return false
}

// P1-UP-N02: same seq with different bytes is not an acknowledgement (409 + §5.4 shape) and
// the original row and file are unchanged.
func TestQA_Upload_SeqReuseWithOtherBytesIsConflict(t *testing.T) {
	app, api, _ := qaApp(t)
	a, b := []byte("FIXTURE:hi-credit-suresh"), []byte("FIXTURE:bn-credit-ramesh")
	id := qaMustUpload(t, api.URL, 0, qaStarted, a)
	code, out := qaUpload(t, api.URL, qaToken("shop-1"), qaFields("shop-1", "device-1", 0, qaStarted, b), b, false)
	if code == 200 || code == 201 || code != 409 || dig(out, "error", "code") == nil {
		t.Fatalf("seq reuse: %d %v, want 409 error", code, out)
	}
	app.S.Mu.Lock()
	c := app.S.Chunks[id]
	sum, path := c.Checksum, c.Path
	app.S.Mu.Unlock()
	got, _ := os.ReadFile(path)
	if sum != Checksum(a) || !bytes.Equal(got, a) || qaChunkCount(app) != 1 {
		t.Fatalf("original chunk changed: sum ok=%v bytes ok=%v rows=%d", sum == Checksum(a), bytes.Equal(got, a), qaChunkCount(app))
	}
}

// P1-UP-N03: deviceId and chunkSeq are validated; no device "" gets registered.
func TestQA_Upload_DeviceAndSeqValidation(t *testing.T) {
	app, api, _ := qaApp(t)
	file := []byte("FIXTURE:hi-credit-suresh")
	for name, mut := range map[string]func(map[string]string){
		"deviceId missing": func(f map[string]string) { delete(f, "deviceId") },
		"deviceId empty":   func(f map[string]string) { f["deviceId"] = "" },
		"chunkSeq abc":     func(f map[string]string) { f["chunkSeq"] = "abc" },
		"chunkSeq -1":      func(f map[string]string) { f["chunkSeq"] = "-1" },
		"chunkSeq empty":   func(f map[string]string) { f["chunkSeq"] = "" },
	} {
		f := qaFields("shop-1", "device-1", 0, qaStarted, file)
		mut(f)
		code, out := qaUpload(t, api.URL, qaToken("shop-1"), f, file, false)
		if code != 400 || !qaErrShape(out, "BAD_REQUEST") {
			t.Errorf("%s: %d %v, want 400 BAD_REQUEST", name, code, out)
		}
	}
	app.S.Mu.Lock()
	_, blank := app.S.Devices[""]
	app.S.Mu.Unlock()
	if blank || qaChunkCount(app) != 0 {
		t.Fatalf("device \"\" registered=%v, chunks=%d", blank, qaChunkCount(app))
	}
}

// P1-UP-N04: uploading into another shop, or with another shop's device, is 403 even with a
// correct checksum; nothing is stored and device-2 is not touched.
func TestQA_Upload_OtherShopForbidden(t *testing.T) {
	app, api, _ := qaApp(t)
	qaSeedShop2(app)
	file := []byte("FIXTURE:hi-credit-suresh")
	for name, f := range map[string]map[string]string{
		"shopId of shop-2":  qaFields("shop-2", "device-1", 0, qaStarted, file),
		"device of shop-2":  qaFields("shop-1", "device-2", 0, qaStarted, file),
		"shop-2 + device-2": qaFields("shop-2", "device-2", 0, qaStarted, file),
	} {
		code, out := qaUpload(t, api.URL, qaToken("shop-1"), f, file, false)
		if code != 403 || !qaErrShape(out, "FORBIDDEN") {
			t.Errorf("%s: %d %v, want 403 FORBIDDEN", name, code, out)
		}
	}
	app.S.Mu.Lock()
	d2 := app.S.Devices["device-2"]
	app.S.Mu.Unlock()
	if d2.LastSeenAt != nil || d2.ChunkCount != 0 || qaChunkCount(app) != 0 || len(qaAudioFiles(t, app)) != 0 {
		t.Fatalf("stored or touched: device-2=%+v chunks=%d", d2, qaChunkCount(app))
	}
}

// P1-UP-N05: codec handling.
func TestQA_Upload_Codecs(t *testing.T) {
	_, api, _ := qaApp(t)
	rows := []struct {
		codec *string
		want  []int
	}{
		{ptr("audio/webm;codecs=opus"), []int{201}},
		{ptr("audio/flac"), []int{415}},
		{ptr(""), []int{400, 415}},
		{nil, []int{400, 415}},
	}
	for i, r := range rows {
		file := []byte("FIXTURE:hi-credit-suresh" + strings.Repeat(" ", i))
		f := qaFields("shop-1", "device-1", i, qaStarted, file)
		if r.codec == nil {
			delete(f, "codec")
		} else {
			f["codec"] = *r.codec
		}
		if code, out := qaUpload(t, api.URL, qaToken("shop-1"), f, file, false); !inInts(code, r.want) {
			t.Errorf("codec %v: %d %v, want %v", r.codec, code, out, r.want)
		}
	}
}

// P1-UP-N06: size limits: exactly 10 MiB is accepted; one byte more is 413 TOO_LARGE; a body
// over 11 MiB is rejected (400/413) quickly.
func TestQA_Upload_SizeLimits(t *testing.T) {
	_, api, _ := qaApp(t)
	tok := qaToken("shop-1")
	ten := bytes.Repeat([]byte{'a'}, 10<<20)
	if code, out := qaUpload(t, api.URL, tok, qaFields("shop-1", "device-1", 0, qaStarted, ten), ten, false); code != 201 {
		t.Errorf("10 MiB: %d %v, want 201", code, out)
	}
	over := append(bytes.Repeat([]byte{'b'}, 10<<20), 'b')
	if code, out := qaUpload(t, api.URL, tok, qaFields("shop-1", "device-1", 1, qaStarted, over), over, false); code != 413 || !qaErrShape(out, "TOO_LARGE") {
		t.Errorf("10 MiB + 1: %d %v, want 413 TOO_LARGE", code, out)
	}
	huge := bytes.Repeat([]byte{'c'}, 12<<20)
	start := time.Now()
	code, _ := qaUpload(t, api.URL, tok, qaFields("shop-1", "device-1", 2, qaStarted, huge), huge, false)
	if !inInts(code, []int{400, 413}) || time.Since(start) > 5*time.Second {
		t.Errorf("12 MiB body: %d after %v, want 400/413 within 5 s", code, time.Since(start))
	}
}

// P1-UP-N07: missing file and bad/missing startedAt → 400 BAD_REQUEST.
func TestQA_Upload_FileAndStartedAt(t *testing.T) {
	_, api, _ := qaApp(t)
	file := []byte("FIXTURE:hi-credit-suresh")
	tok := qaToken("shop-1")
	if code, out := qaUpload(t, api.URL, tok, qaFields("shop-1", "device-1", 0, qaStarted, file), nil, true); code != 400 || !qaErrShape(out, "BAD_REQUEST") {
		t.Errorf("no file: %d %v", code, out)
	}
	for _, s := range []*string{ptr("2026-12-04 10:00"), ptr(""), nil} {
		f := qaFields("shop-1", "device-1", 0, qaStarted, file)
		if s == nil {
			delete(f, "startedAt")
		} else {
			f["startedAt"] = *s
		}
		if code, out := qaUpload(t, api.URL, tok, f, file, false); code != 400 || !qaErrShape(out, "BAD_REQUEST") {
			t.Errorf("startedAt %v: %d %v, want 400 BAD_REQUEST", s, code, out)
		}
	}
}

// P1-UP-N10: durationSec must be a positive number (§5.4); nothing stored.
func TestQA_Upload_DurationValidation(t *testing.T) {
	app, api, _ := qaApp(t)
	file := []byte("FIXTURE:hi-credit-suresh")
	for _, d := range []*string{nil, ptr("0"), ptr("-5"), ptr("abc")} {
		f := qaFields("shop-1", "device-1", 0, qaStarted, file)
		if d == nil {
			delete(f, "durationSec")
		} else {
			f["durationSec"] = *d
		}
		if code, out := qaUpload(t, api.URL, qaToken("shop-1"), f, file, false); code != 400 || !qaErrShape(out, "BAD_REQUEST") {
			t.Errorf("durationSec %v: %d %v, want 400 BAD_REQUEST", d, code, out)
		}
	}
	if qaChunkCount(app) != 0 {
		t.Fatalf("chunks stored: %d", qaChunkCount(app))
	}
}
