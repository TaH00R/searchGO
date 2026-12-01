package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	corpus "search-engine/internal/storage"
)

func TestCrawlChildProcess(t *testing.T) {
	if os.Getenv("SEARCHGO_CRASH_TEST_CHILD") != "1" {
		return
	}
	for i, arg := range os.Args {
		if arg == "--" {
			os.Args = append([]string{os.Args[0]}, os.Args[i+1:]...)
			flag.CommandLine = flag.NewFlagSet(os.Args[0], flag.ContinueOnError)
			if err := run(); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			os.Exit(0)
		}
	}
	t.Fatal("missing child arguments")
}

func crawlTestProcess(ctx context.Context, args ...string) *exec.Cmd {
	command := exec.CommandContext(ctx, os.Args[0], append([]string{"-test.run=^TestCrawlChildProcess$", "--"}, args...)...)
	command.Env = append(os.Environ(), "SEARCHGO_CRASH_TEST_CHILD=1")
	return command
}

func TestAbruptProcessRecovery(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	entered := make(chan struct{}, 1)
	var nextRequests atomic.Int64
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/robots.txt":
			fmt.Fprint(w, "User-agent: *\nAllow: /\n")
		case "/":
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprint(w, `<html><body>Root unique text <a href="/next">Next</a></body></html>`)
		case "/next":
			if nextRequests.Add(1) == 1 {
				entered <- struct{}{}
				select {
				case <-r.Context().Done():
				case <-ctx.Done():
				}
				return
			}
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprint(w, "<html><body>Second unique text</body></html>")
		default:
			http.NotFound(w, r)
		}
	}))
	defer site.Close()
	defer cancel()
	dir := t.TempDir()
	output := filepath.Join(dir, "documents.jsonl")
	db := filepath.Join(dir, "frontier.db")
	args := []string{"-seed", site.URL, "-frontier", "sqlite", "-frontier-db", db, "-output", output, "-limit", "2", "-workers", "2", "-delay", "1s", "-progress", "0"}
	child := crawlTestProcess(ctx, args...)
	var logs bytes.Buffer
	child.Stdout = &logs
	child.Stderr = &logs
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- child.Wait() }()
	waited := false
	defer func() {
		if !waited {
			_ = child.Process.Kill()
			<-done
		}
	}()
	select {
	case <-entered:
	case err := <-done:
		waited = true
		t.Fatalf("child exited before interruption: %v\n%s", err, logs.String())
	case <-ctx.Done():
		t.Fatal("child did not reach in-progress request")
	}
	if err := child.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err == nil {
		waited = true
		t.Fatal("child was not terminated")
	}
	waited = true
	before, err := corpus.InspectDocumentStorage(output)
	if err != nil || before.Documents != 1 {
		t.Fatalf("expected first committed document: %+v %v\n%s", before, err, logs.String())
	}
	resumed := crawlTestProcess(ctx, append(args, "-resume")...)
	result, err := resumed.CombinedOutput()
	if err != nil {
		t.Fatalf("resume failed: %v\n%s", err, result)
	}
	if !strings.Contains(string(result), "Recovered interrupted tasks: 1") {
		t.Fatalf("missing recovered task: %s", result)
	}
	after, err := corpus.InspectDocumentStorage(output)
	if err != nil || after.Documents != 2 || after.TrailingBytes != 0 {
		t.Fatalf("invalid recovered corpus: %+v %v", after, err)
	}
	if nextRequests.Load() != 2 {
		t.Fatalf("expected exactly two requests to interrupted URL, got %d", nextRequests.Load())
	}
}

func TestDashboardBindFailureDoesNotCreateCorpus(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	dir := t.TempDir()
	db := filepath.Join(dir, "frontier.db")
	output := filepath.Join(dir, "documents.jsonl")
	port := strconv.Itoa(listener.Addr().(*net.TCPAddr).Port)
	result, err := crawlTestProcess(ctx, "-seed", "https://example.com/", "-frontier", "sqlite", "-frontier-db", db, "-output", output, "-dashboard", "-dashboard-port", port).CombinedOutput()
	if err == nil || !strings.Contains(string(result), "starting dashboard:") {
		t.Fatalf("expected bind failure: %v %s", err, result)
	}
	for _, path := range []string{db, output, db + ".lock", output + ".lock"} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("unexpected corpus path: %s (%v)", path, err)
		}
	}
}
