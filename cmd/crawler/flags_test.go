package main

import "testing"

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
