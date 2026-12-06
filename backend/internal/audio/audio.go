// Package audio handles audio probing, 16 kHz mono WAV decoding, voice activity detection (VAD),
// speech-segment joining with original-time mapping, and redacted span cutting (execution-plan
// P18, ADR-009, ADR-013, ADR-016).
//
// Responsibility:
//   - Decode arbitrary uploaded audio (MP3/MP4/WAV/WebM/OGG/FLAC) to 16 kHz mono PCM WAV via
//     ffmpeg (with optional RNNoise arnndn filter when a model path is configured), returning
//     ErrCorruptAudio for undecodable or empty inputs.
//   - Detect speech segments via a pluggable VAD interface (pure-Go energy/ZCR VAD by default).
//   - Join speech segments into one cleaned WAV and build a TimeMap back to original chunk time.
//   - Cut redacted personal-speech time spans out of audio (via ffmpeg or directly on PCM WAV).
//
// It never calls any network endpoint or LLM, and never logs audio bytes.
package audio

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// SampleRate is the canonical sample rate (16 kHz mono 16-bit PCM) used for VAD and STT.
const SampleRate = 16000

// ErrCorruptAudio marks undecodable, truncated, or structurally invalid audio (ADR-016 §5).
var ErrCorruptAudio = errors.New("audio: corrupt or undecodable input")

// Segment is a contiguous speech span [StartSec, EndSec) in original chunk time.
type Segment struct {
	StartSec float64
	EndSec   float64
}

// TimeMap maps timestamps in the joined speech-only WAV back to original chunk timestamps.
type TimeMap struct {
	entries []mapEntry
}

type mapEntry struct {
	cleanStart float64
	cleanEnd   float64
	origStart  float64
}

// ToOriginal maps cleanedSec (seconds into the joined speech-only audio) back to original chunk
// seconds. Out-of-range values clamp to the nearest boundary.
func (tm TimeMap) ToOriginal(cleanedSec float64) float64 {
	if len(tm.entries) == 0 {
		if cleanedSec < 0 {
			return 0
		}
		return cleanedSec
	}
	if cleanedSec <= 0 {
		return tm.entries[0].origStart
	}
	for _, e := range tm.entries {
		if cleanedSec <= e.cleanEnd+1e-9 {
			off := cleanedSec - e.cleanStart
			if off < 0 {
				off = 0
			}
			return math.Round((e.origStart+off)*1000) / 1000
		}
	}
	last := tm.entries[len(tm.entries)-1]
	return math.Round((last.origStart+(last.cleanEnd-last.cleanStart))*1000) / 1000
}

// CommandRunner runs external media commands (ffmpeg/ffprobe). Injectable for unit tests.
type CommandRunner interface {
	Run(ctx context.Context, name string, args ...string) ([]byte, error)
}

// ExecRunner executes commands on the host/container PATH.
type ExecRunner struct{}

func (ExecRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	return cmd.CombinedOutput()
}

// VAD detects speech segments on 16 kHz mono PCM samples (normalized in [-1, 1]).
type VAD interface {
	Detect(samples []int16, sampleRate int) []Segment
}

// EnergyVAD is a deterministic frame-based RMS speech detector (no CGO dependency).
// Pure silence and low-amplitude background noise yield zero segments.
type EnergyVAD struct {
	FrameMS      int     // default 30 ms
	RMSThreshold float64 // normalized [0..1] amplitude threshold, default 0.015 (~ -36 dBFS)
	MinSpeechSec float64 // minimum burst duration to keep, default 0.15 s
	MergeGapSec  float64 // merge gaps shorter than this, default 0.40 s
	PaddingSec   float64 // pad speech boundaries slightly, default 0.10 s
}

// Detect returns speech segments in ascending time order.
func (v EnergyVAD) Detect(samples []int16, sampleRate int) []Segment {
	if len(samples) == 0 || sampleRate <= 0 {
		return nil
	}
	frameMS := v.FrameMS
	if frameMS <= 0 {
		frameMS = 30
	}
	thresh := v.RMSThreshold
	if thresh <= 0 {
		thresh = 0.015
	}
	minSpeech := v.MinSpeechSec
	if minSpeech <= 0 {
		minSpeech = 0.15
	}
	mergeGap := v.MergeGapSec
	if mergeGap <= 0 {
		mergeGap = 0.40
	}
	pad := v.PaddingSec
	if pad <= 0 {
		pad = 0.10
	}

	frameLen := sampleRate * frameMS / 1000
	if frameLen <= 0 {
		return nil
	}
	totalDur := float64(len(samples)) / float64(sampleRate)

	var raw []Segment
	inSpeech := false
	startIdx := 0
	for i := 0; i+frameLen <= len(samples); i += frameLen {
		var sumSq float64
		for j := i; j < i+frameLen; j++ {
			f := float64(samples[j]) / 32768.0
			sumSq += f * f
		}
		rms := math.Sqrt(sumSq / float64(frameLen))
		if rms >= thresh {
			if !inSpeech {
				inSpeech = true
				startIdx = i
			}
		} else if inSpeech {
			raw = append(raw, Segment{
				StartSec: float64(startIdx) / float64(sampleRate),
				EndSec:   float64(i) / float64(sampleRate),
			})
			inSpeech = false
		}
	}
	if inSpeech {
		raw = append(raw, Segment{
			StartSec: float64(startIdx) / float64(sampleRate),
			EndSec:   totalDur,
		})
	}

	// Filter short impulsive clicks, apply boundary padding, and merge nearby segments.
	var merged []Segment
	for _, s := range raw {
		if s.EndSec-s.StartSec < minSpeech {
			continue
		}
		st := math.Max(0, s.StartSec-pad)
		en := math.Min(totalDur, s.EndSec+pad)
		if len(merged) > 0 && st-merged[len(merged)-1].EndSec <= mergeGap {
			if en > merged[len(merged)-1].EndSec {
				merged[len(merged)-1].EndSec = en
			}
		} else {
			merged = append(merged, Segment{StartSec: st, EndSec: en})
		}
	}
	return merged
}

// ReadWAV16kMono parses a standard 16-bit PCM WAV byte slice. Returns ErrCorruptAudio on invalid
// headers or unsupported encoding.
func ReadWAV16kMono(data []byte) (samples []int16, sampleRate int, err error) {
	if len(data) < 44 || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WAVE" {
		return nil, 0, fmt.Errorf("%w: not a RIFF/WAVE file", ErrCorruptAudio)
	}
	var (
		audioFormat   uint16
		numChannels   uint16
		bitsPerSample uint16
		sr            uint32
		pcm           []byte
		foundFmt      bool
	)
	off := 12
	for off+8 <= len(data) {
		chunkID := string(data[off : off+4])
		chunkSize := int(binary.LittleEndian.Uint32(data[off+4 : off+8]))
		off += 8
		if chunkSize < 0 || off+chunkSize > len(data) {
			return nil, 0, fmt.Errorf("%w: truncated chunk %q", ErrCorruptAudio, chunkID)
		}
		body := data[off : off+chunkSize]
		switch chunkID {
		case "fmt ":
			if len(body) < 16 {
				return nil, 0, fmt.Errorf("%w: short fmt chunk", ErrCorruptAudio)
			}
			audioFormat = binary.LittleEndian.Uint16(body[0:2])
			numChannels = binary.LittleEndian.Uint16(body[2:4])
			sr = binary.LittleEndian.Uint32(body[4:8])
			bitsPerSample = binary.LittleEndian.Uint16(body[14:16])
			foundFmt = true
		case "data":
			pcm = body
		}
		off += chunkSize
		if chunkSize%2 == 1 && off < len(data) {
			off++ // RIFF word alignment
		}
	}
	if !foundFmt || pcm == nil || audioFormat != 1 || numChannels != 1 || bitsPerSample != 16 || sr == 0 {
		return nil, 0, fmt.Errorf("%w: expected 16-bit mono PCM WAV", ErrCorruptAudio)
	}
	n := len(pcm) / 2
	out := make([]int16, n)
	for i := 0; i < n; i++ {
		out[i] = int16(binary.LittleEndian.Uint16(pcm[i*2 : i*2+2]))
	}
	return out, int(sr), nil
}

// WriteWAV16kMono encodes mono 16-bit PCM samples as a standard RIFF/WAVE file.
func WriteWAV16kMono(samples []int16, sampleRate int) []byte {
	dataSize := len(samples) * 2
	buf := bytes.NewBuffer(make([]byte, 0, 44+dataSize))
	buf.WriteString("RIFF")
	_ = binary.Write(buf, binary.LittleEndian, uint32(36+dataSize))
	buf.WriteString("WAVE")
	buf.WriteString("fmt ")
	_ = binary.Write(buf, binary.LittleEndian, uint32(16))           // PCM fmt chunk size
	_ = binary.Write(buf, binary.LittleEndian, uint16(1))            // PCM
	_ = binary.Write(buf, binary.LittleEndian, uint16(1))            // mono
	_ = binary.Write(buf, binary.LittleEndian, uint32(sampleRate))   // sample rate
	_ = binary.Write(buf, binary.LittleEndian, uint32(sampleRate*2)) // byte rate
	_ = binary.Write(buf, binary.LittleEndian, uint16(2))            // block align
	_ = binary.Write(buf, binary.LittleEndian, uint16(16))           // bits per sample
	buf.WriteString("data")
	_ = binary.Write(buf, binary.LittleEndian, uint32(dataSize))
	for _, s := range samples {
		_ = binary.Write(buf, binary.LittleEndian, s)
	}
	return buf.Bytes()
}

// JoinSegments extracts the speech segments from samples, concatenates them into one PCM WAV,
// and returns the TimeMap mapping cleaned timestamps back to original chunk seconds.
func JoinSegments(samples []int16, sampleRate int, segs []Segment) ([]byte, TimeMap) {
	if len(samples) == 0 || sampleRate <= 0 || len(segs) == 0 {
		return nil, TimeMap{}
	}
	sorted := append([]Segment(nil), segs...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].StartSec < sorted[j].StartSec })

	var joined []int16
	var tm TimeMap
	cleanCursor := 0.0
	for _, s := range sorted {
		stIdx := int(math.Round(s.StartSec * float64(sampleRate)))
		enIdx := int(math.Round(s.EndSec * float64(sampleRate)))
		if stIdx < 0 {
			stIdx = 0
		}
		if enIdx > len(samples) {
			enIdx = len(samples)
		}
		if enIdx <= stIdx {
			continue
		}
		dur := float64(enIdx-stIdx) / float64(sampleRate)
		tm.entries = append(tm.entries, mapEntry{
			cleanStart: cleanCursor,
			cleanEnd:   cleanCursor + dur,
			origStart:  float64(stIdx) / float64(sampleRate),
		})
		joined = append(joined, samples[stIdx:enIdx]...)
		cleanCursor += dur
	}
	if len(joined) == 0 {
		return nil, TimeMap{}
	}
	return WriteWAV16kMono(joined, sampleRate), tm
}

// CutWAVSpans removes every redacted [StartSec, EndSec) span from a 16-bit mono PCM WAV,
// returning the cleaned WAV bytes with personal speech physically excised (ADR-013).
func CutWAVSpans(wavData []byte, redact []Segment) ([]byte, error) {
	samples, sr, err := ReadWAV16kMono(wavData)
	if err != nil {
		return nil, err
	}
	if len(redact) == 0 {
		return append([]byte(nil), wavData...), nil
	}
	spans := mergeSpans(redact)
	var kept []int16
	cursor := 0
	for _, sp := range spans {
		st := clampInt(int(math.Round(sp.StartSec*float64(sr))), 0, len(samples))
		en := clampInt(int(math.Round(sp.EndSec*float64(sr))), 0, len(samples))
		if st > cursor {
			kept = append(kept, samples[cursor:st]...)
		}
		if en > cursor {
			cursor = en
		}
	}
	if cursor < len(samples) {
		kept = append(kept, samples[cursor:]...)
	}
	return WriteWAV16kMono(kept, sr), nil
}

func mergeSpans(in []Segment) []Segment {
	cp := append([]Segment(nil), in...)
	sort.Slice(cp, func(i, j int) bool { return cp[i].StartSec < cp[j].StartSec })
	var out []Segment
	for _, s := range cp {
		if s.EndSec <= s.StartSec {
			continue
		}
		if len(out) > 0 && s.StartSec <= out[len(out)-1].EndSec {
			if s.EndSec > out[len(out)-1].EndSec {
				out[len(out)-1].EndSec = s.EndSec
			}
		} else {
			out = append(out, s)
		}
	}
	return out
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// Processor decodes, denoises (when RNNoiseModel is set), runs VAD, and cuts redacted spans.
type Processor struct {
	Runner       CommandRunner // nil = ExecRunner
	VAD          VAD           // nil = EnergyVAD{}
	RNNoiseModel string        // optional path to RNNoise .rnnn model for ffmpeg arnndn
	TempDir      string        // default os.TempDir()
}

func (p Processor) runner() CommandRunner {
	if p.Runner != nil {
		return p.Runner
	}
	return ExecRunner{}
}

func (p Processor) vad() VAD {
	if p.VAD != nil {
		return p.VAD
	}
	return EnergyVAD{}
}

// DecodeTo16kMonoWAV converts raw audio bytes to 16 kHz mono PCM WAV. If the input is already
// a valid 16 kHz mono 16-bit PCM WAV and no RNNoise model is configured, it is accepted directly
// without shelling out (so unit tests run without ffmpeg). Otherwise it probes and decodes with
// ffmpeg, returning ErrCorruptAudio on invalid input.
func (p Processor) DecodeTo16kMonoWAV(ctx context.Context, raw []byte, codec string) ([]byte, error) {
	if len(raw) == 0 {
		return nil, fmt.Errorf("%w: empty audio", ErrCorruptAudio)
	}
	if p.RNNoiseModel == "" && (codec == "audio/wav" || (len(raw) >= 12 && string(raw[0:4]) == "RIFF" && string(raw[8:12]) == "WAVE")) {
		if _, sr, err := ReadWAV16kMono(raw); err == nil && sr == SampleRate {
			return raw, nil
		}
	}

	dir, err := os.MkdirTemp(p.TempDir, "galla-audio-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)

	inPath := filepath.Join(dir, "in"+extForCodec(codec))
	outPath := filepath.Join(dir, "out.wav")
	if err := os.WriteFile(inPath, raw, 0o600); err != nil {
		return nil, err
	}

	// Probe first so corrupt files fail fast.
	if _, err := p.runner().Run(ctx, "ffprobe", "-v", "error", "-select_streams", "a:0", "-show_entries", "stream=codec_type", "-of", "csv=p=0", inPath); err != nil {
		return nil, fmt.Errorf("%w: ffprobe failed", ErrCorruptAudio)
	}

	args := []string{"-v", "error", "-y", "-i", inPath}
	if p.RNNoiseModel != "" {
		if _, err := os.Stat(p.RNNoiseModel); err == nil {
			args = append(args, "-af", "arnndn=m="+p.RNNoiseModel)
		}
	}
	args = append(args, "-ac", "1", "-ar", fmt.Sprintf("%d", SampleRate), "-c:a", "pcm_s16le", outPath)
	if _, err := p.runner().Run(ctx, "ffmpeg", args...); err != nil {
		return nil, fmt.Errorf("%w: ffmpeg decode failed", ErrCorruptAudio)
	}
	wav, err := os.ReadFile(outPath)
	if err != nil {
		return nil, fmt.Errorf("%w: read decoded wav", ErrCorruptAudio)
	}
	if _, _, err := ReadWAV16kMono(wav); err != nil {
		return nil, err
	}
	return wav, nil
}

// DetectAndJoin runs VAD on wavData (16 kHz mono PCM WAV) and joins speech segments into one
// cleaned WAV with a TimeMap back to original chunk time. Returns nil wav when there is no speech.
func (p Processor) DetectAndJoin(wavData []byte) ([]byte, TimeMap, []Segment, error) {
	samples, sr, err := ReadWAV16kMono(wavData)
	if err != nil {
		return nil, TimeMap{}, nil, err
	}
	segs := p.vad().Detect(samples, sr)
	if len(segs) == 0 {
		return nil, TimeMap{}, nil, nil
	}
	joined, tm := JoinSegments(samples, sr, segs)
	return joined, tm, segs, nil
}

// CutSpans removes redacted personal-speech spans from raw audio bytes (ADR-013), returning
// cleaned WAV bytes. If raw is already 16 kHz mono PCM WAV, cuts directly in Go; otherwise
// decodes via ffmpeg first.
func (p Processor) CutSpans(ctx context.Context, raw []byte, codec string, redact []Segment) ([]byte, error) {
	wav, err := p.DecodeTo16kMonoWAV(ctx, raw, codec)
	if err != nil {
		return nil, err
	}
	return CutWAVSpans(wav, redact)
}

func extForCodec(codec string) string {
	switch strings.ToLower(strings.TrimSpace(codec)) {
	case "audio/mpeg", "audio/mp3":
		return ".mp3"
	case "audio/mp4", "audio/aac":
		return ".m4a"
	case "audio/webm":
		return ".webm"
	case "audio/ogg":
		return ".ogg"
	case "audio/flac":
		return ".flac"
	default:
		return ".wav"
	}
}
