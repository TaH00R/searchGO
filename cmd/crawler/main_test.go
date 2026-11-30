package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestSeedList(t *testing.T) {
	var seeds seedList

	inputs := []string{
		"https://example.com",
		"https://example.org",
	}

	for _, input := range inputs {
		if err := seeds.Set(input); err != nil {
			t.Fatal(err)
		}
	}

	if len(seeds) != 2 {
		t.Fatal("incorrect seed count")
	}

	if err := seeds.Set("   "); err == nil {
		t.Fatal("empty seed was accepted")
	}
}

func TestLoadSeedFile(t *testing.T) {
	path := filepath.Join(
		t.TempDir(),
		"seeds.txt",
	)

	content := `
# Example seed file

https://example.com

https://example.org
# Comment
https://example.net
`

	if err := os.WriteFile(
		path,
		[]byte(content),
		0644,
	); err != nil {

		t.Fatal(err)
	}

	seeds, err := loadSeedFile(path)

	if err != nil {
		t.Fatal(err)
	}

	expected := []string{
		"https://example.com",
		"https://example.org",
		"https://example.net",
	}

	if !reflect.DeepEqual(seeds, expected) {
		t.Fatalf(
			"expected %v, got %v",
			expected,
			seeds,
		)
	}
}

func TestLoadMissingSeedFile(t *testing.T) {
	path := filepath.Join(
		t.TempDir(),
		"missing.txt",
	)

	if _, err := loadSeedFile(path); err == nil {
		t.Fatal("missing seed file was accepted")
	}
}

func TestNormalizeSeeds(t *testing.T) {
	seeds := []string{
		"https://example.com/",
		"https://example.com/",
		"https://example.org/",
	}

	normalized, err := normalizeSeeds(seeds)

	if err != nil {
		t.Fatal(err)
	}

	if len(normalized) != 2 {
		t.Fatal("duplicate seed was not removed")
	}
}

func TestNormalizeInvalidSeeds(t *testing.T) {
	_, err := normalizeSeeds(
		[]string{"not-a-valid-url"},
	)

	if err == nil {
		t.Fatal("invalid URL was accepted")
	}
}
