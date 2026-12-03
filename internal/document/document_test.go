package document

import "testing"

func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig()

	if cfg.RemoveStopWords {
		t.Fatal("stop-word filtering should be disabled")
	}

	if cfg.EnableStemming {
		t.Fatal("stemming should be disabled")
	}

	if cfg.MaxTokenLength != 128 {
		t.Fatalf("unexpected token limit: %d", cfg.MaxTokenLength)
	}

	if cfg.MaxDocumentSize != 4*1024*1024 {
		t.Fatalf("unexpected document limit: %d", cfg.MaxDocumentSize)
	}
}
