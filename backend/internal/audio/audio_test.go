package audio

import (
	"context"
	"errors"
	"math"
	"testing"
)

// synthWAV builds a synthetic 16 kHz mono PCM WAV from a sequence of (durationSec, freqHz, amp)
// segments. amp == 0 produces pure silence. Never reads audio-sample/.
func synthWAV(parts []struct {
	dur  float64
	freq float64
	amp  float64
}) []byte {
	var samples []int16
	for _, p := range parts {
		n := int(math.Round(p.dur * SampleRate))
		for i := 0; i < n; i++ {
			v := p.amp * math.Sin(2*math.Pi*p.freq*float64(i)/SampleRate)
			samples = append(samples, int16(v*32767))
		}
	}
	return WriteWAV16kMono(samples, SampleRate)
}

func TestVAD_SilenceProducesZeroSegments(t *testing.T) {
	wav := synthWAV([]struct{ dur, freq, amp float64 }{
		{2.0, 0, 0.0},
		{1.0, 200, 0.002}, // quiet room hum below threshold
	})
	p := Processor{}
	joined, _, segs, err := p.DetectAndJoin(wav)
	if err != nil {
		t.Fatal(err)
	}
	if len(segs) != 0 || joined != nil {
		t.Fatalf("expected zero segments for silence, got %+v", segs)
	}
}

func TestVAD_FindsSegmentsAndTimeMapIsAccurate(t *testing.T) {
	// 1.0s silence -> 1.0s tone [1.0..2.0] -> 1.5s silence -> 1.0s tone [3.5..4.5] -> 0.5s silence
	wav := synthWAV([]struct{ dur, freq, amp float64 }{
		{1.0, 0, 0.0},
		{1.0, 440, 0.4},
		{1.5, 0, 0.0},
		{1.0, 520, 0.4},
		{0.5, 0, 0.0},
	})
	p := Processor{}
	joined, tm, segs, err := p.DetectAndJoin(wav)
	if err != nil {
		t.Fatal(err)
	}
	if len(segs) != 2 {
		t.Fatalf("expected 2 speech segments, got %d (%+v)", len(segs), segs)
	}
	if joined == nil {
		t.Fatal("expected non-empty joined WAV")
	}
	// First segment starts around ~0.9s (with 0.1s pad); midpoint of first segment in joined audio
	// (~0.6s) should map near 1.5s original time.
	orig1 := tm.ToOriginal(0.6)
	if orig1 < 1.3 || orig1 > 1.7 {
		t.Fatalf("ToOriginal(0.6) = %.3f, want ~1.5s", orig1)
	}
	// Second segment starts right after first segment (~1.2s in joined audio) and maps to ~3.4s..4.6s.
	seg1Dur := segs[0].EndSec - segs[0].StartSec
	orig2 := tm.ToOriginal(seg1Dur + 0.5)
	if orig2 < 3.6 || orig2 > 4.2 {
		t.Fatalf("ToOriginal(seg1+0.5) = %.3f, want ~3.9s", orig2)
	}
}

func TestCutWAVSpans_RemovesPersonalSpan(t *testing.T) {
	// 3.0s audio: cut [1.0..2.0] -> remaining duration should be 2.0s.
	wav := synthWAV([]struct{ dur, freq, amp float64 }{
		{1.0, 440, 0.4},
		{1.0, 880, 0.4},
		{1.0, 440, 0.4},
	})
	cut, err := CutWAVSpans(wav, []Segment{{StartSec: 1.0, EndSec: 2.0}})
	if err != nil {
		t.Fatal(err)
	}
	samples, sr, err := ReadWAV16kMono(cut)
	if err != nil {
		t.Fatal(err)
	}
	dur := float64(len(samples)) / float64(sr)
	if math.Abs(dur-2.0) > 0.02 {
		t.Fatalf("cut duration = %.3fs, want 2.0s", dur)
	}
}

type failingRunner struct{}

func (failingRunner) Run(context.Context, string, ...string) ([]byte, error) {
	return []byte("Invalid data found"), errors.New("exit status 1")
}

func TestDecodeTo16kMonoWAV_CorruptAudio(t *testing.T) {
	p := Processor{Runner: failingRunner{}}
	if _, err := p.DecodeTo16kMonoWAV(context.Background(), []byte("not-audio-bytes"), "audio/mpeg"); !errors.Is(err, ErrCorruptAudio) {
		t.Fatalf("got %v, want ErrCorruptAudio", err)
	}
	if _, err := p.DecodeTo16kMonoWAV(context.Background(), nil, "audio/wav"); !errors.Is(err, ErrCorruptAudio) {
		t.Fatalf("empty input: got %v, want ErrCorruptAudio", err)
	}
}
