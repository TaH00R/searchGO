package server

import (
	"testing"
	"time"
)

func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig()

	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}

	if cfg.Address != "127.0.0.1:8080" {
		t.Fatal("unexpected default address")
	}

	if cfg.MaxResults != 100 {
		t.Fatal("unexpected maximum results")
	}

	if cfg.MaxQueryBytes != 4096 {
		t.Fatal("unexpected maximum query size")
	}

	if cfg.ShutdownTimeout != 10*time.Second {
		t.Fatal("unexpected shutdown timeout")
	}
}

func TestConfigValidation(t *testing.T) {
	tests := []struct {
		name   string
		change func(*Config)
	}{
		{
			"Address",
			func(c *Config) {
				c.Address = ""
			},
		},
		{
			"ReadHeaderTimeout",
			func(c *Config) {
				c.ReadHeaderTimeout = 0
			},
		},
		{
			"ReadTimeout",
			func(c *Config) {
				c.ReadTimeout = 0
			},
		},
		{
			"WriteTimeout",
			func(c *Config) {
				c.WriteTimeout = 0
			},
		},
		{
			"IdleTimeout",
			func(c *Config) {
				c.IdleTimeout = 0
			},
		},
		{
			"ShutdownTimeout",
			func(c *Config) {
				c.ShutdownTimeout = 0
			},
		},
		{
			"MaxHeaderBytes",
			func(c *Config) {
				c.MaxHeaderBytes = 0
			},
		},
		{
			"MaxQueryBytes",
			func(c *Config) {
				c.MaxQueryBytes = 0
			},
		},
		{
			"MaxResults",
			func(c *Config) {
				c.MaxResults = 0
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := DefaultConfig()
			tc.change(&cfg)

			if err := cfg.Validate(); err == nil {
				t.Fatal("expected configuration error")
			}
		})
	}
}
