package transcribe

import (
	"testing"
	"time"

	"voicetask/internal/domain"
)

func input(accent string, noise float64) AudioInput {
	return AudioInput{
		AudioID:    "audio-1",
		Speaker:    domain.Speaker{ID: "spk", Name: "tester"},
		Range:      domain.AudioRange{StartMS: 0, EndMS: 1000},
		Accent:     accent,
		NoiseLevel: noise,
		PseudoText: "请 王 明天 完成 评审",
	}
}

func TestMockIsDeterministicAndAnnotatesAcoustics(t *testing.T) {
	m := New()
	now := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)

	first := m.Transcribe(input("mandarin", 0.1), 1, now)
	second := m.Transcribe(input("mandarin", 0.1), 1, now)
	if first.Confidence != second.Confidence || first.Text != second.Text {
		t.Fatal("same input must produce identical transcript")
	}
	if first.Accent != "mandarin" || first.NoiseLevel != 0.1 || first.SNRDB <= 0 {
		t.Fatalf("acoustic evidence missing: %+v", first)
	}
}

func TestNoiseAndAccentReduceConfidenceAndKeepAlternatives(t *testing.T) {
	m := New()
	now := time.Now()

	clean := m.Transcribe(input("mandarin", 0.05), 1, now)
	noisy := m.Transcribe(input("sichuan", 0.95), 1, now)

	if noisy.Confidence >= clean.Confidence {
		t.Fatalf("noisy/accented audio should be less confident: %.2f vs %.2f", noisy.Confidence, clean.Confidence)
	}
	if len(noisy.Uncertain) == 0 {
		t.Fatal("noisy audio must surface uncertain tokens")
	}
	found := false
	for _, tok := range noisy.Uncertain {
		if tok.Text == "王" && len(tok.Alternatives) > 0 {
			found = true
		}
	}
	if !found {
		t.Fatalf("low-confidence name token must retain alternatives: %+v", noisy.Uncertain)
	}
}
