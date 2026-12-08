package server

import (
	"fmt"
	"time"
)

type Config struct {
	Address               string
	ReadHeaderTimeout     time.Duration
	ReadTimeout           time.Duration
	WriteTimeout          time.Duration
	IdleTimeout           time.Duration
	ShutdownTimeout       time.Duration
	QueryTimeout          time.Duration
	MaxHeaderBytes        int
	MaxQueryBytes         int
	MaxResults            int
	MaxConcurrentSearches int
}

func DefaultConfig() Config {
	return Config{
		Address:               "127.0.0.1:8080",
		ReadHeaderTimeout:     5 * time.Second,
		ReadTimeout:           10 * time.Second,
		WriteTimeout:          10 * time.Second,
		IdleTimeout:           60 * time.Second,
		ShutdownTimeout:       10 * time.Second,
		QueryTimeout:          250 * time.Millisecond,
		MaxHeaderBytes:        16 * 1024,
		MaxQueryBytes:         4096,
		MaxResults:            100,
		MaxConcurrentSearches: 128,
	}
}

func (c Config) Validate() error {
	if c.Address == "" {
		return fmt.Errorf("empty listen address")
	}

	if c.ReadHeaderTimeout <= 0 {
		return fmt.Errorf("invalid read header timeout")
	}

	if c.ReadTimeout <= 0 {
		return fmt.Errorf("invalid read timeout")
	}

	if c.WriteTimeout <= 0 {
		return fmt.Errorf("invalid write timeout")
	}

	if c.IdleTimeout <= 0 {
		return fmt.Errorf("invalid idle timeout")
	}

	if c.ShutdownTimeout <= 0 {
		return fmt.Errorf("invalid shutdown timeout")
	}

	if c.QueryTimeout <= 0 {
		return fmt.Errorf("invalid query timeout")
	}

	if c.QueryTimeout >= c.WriteTimeout {
		return fmt.Errorf(
			"query timeout must be less than write timeout",
		)
	}

	if c.MaxHeaderBytes <= 0 {
		return fmt.Errorf("invalid maximum header size")
	}

	if c.MaxQueryBytes <= 0 {
		return fmt.Errorf("invalid maximum query size")
	}

	if c.MaxResults <= 0 {
		return fmt.Errorf("invalid maximum result count")
	}

	if c.MaxConcurrentSearches <= 0 {
		return fmt.Errorf("invalid maximum concurrent searches")
	}

	return nil
}
