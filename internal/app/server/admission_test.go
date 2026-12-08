package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
)

func TestAdmissionConfig(t *testing.T) {
	cfg := DefaultConfig()

	if cfg.MaxConcurrentSearches != 128 {
		t.Fatal("incorrect default capacity")
	}

	cfg.MaxConcurrentSearches = 0

	if err := cfg.Validate(); err == nil {
		t.Fatal("expected invalid capacity error")
	}

	cfg.MaxConcurrentSearches = -1

	if err := cfg.Validate(); err == nil {
		t.Fatal("expected negative capacity error")
	}
}

func TestAdmissionAcquireRelease(t *testing.T) {
	controller := newAdmissionController(2)

	if !controller.tryAcquire() {
		t.Fatal("first acquisition failed")
	}

	if !controller.tryAcquire() {
		t.Fatal("second acquisition failed")
	}

	if controller.tryAcquire() {
		t.Fatal("capacity exceeded")
	}

	stats := controller.Stats()

	if stats.Active != 2 ||
		stats.Peak != 2 ||
		stats.Admitted != 2 ||
		stats.Rejected != 1 {
		t.Fatalf("incorrect statistics: %+v", stats)
	}

	controller.release()

	if !controller.tryAcquire() {
		t.Fatal("released permit was not reusable")
	}

	controller.release()
	controller.release()

	stats = controller.Stats()

	if stats.Active != 0 ||
		stats.Completed != 3 ||
		stats.Admitted != 3 ||
		stats.Peak != 2 {
		t.Fatalf("incorrect final statistics: %+v", stats)
	}
}

func TestAdmissionOverload(t *testing.T) {
	controller := newAdmissionController(1)

	if !controller.tryAcquire() {
		t.Fatal("failed to occupy capacity")
	}

	defer controller.release()

	var executed atomic.Bool

	handler := controller.wrap(
		func(w http.ResponseWriter, r *http.Request) {
			executed.Store(true)
			w.WriteHeader(http.StatusOK)
		},
	)

	request := httptest.NewRequest(
		http.MethodGet,
		"/search?q=go",
		nil,
	)

	recorder := httptest.NewRecorder()

	handler(recorder, request)

	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", recorder.Code)
	}

	if recorder.Header().Get("Retry-After") != "1" {
		t.Fatal("missing retry header")
	}

	if executed.Load() {
		t.Fatal("rejected handler was executed")
	}
}

func TestAdmissionRecovery(t *testing.T) {
	controller := newAdmissionController(1)

	handler := controller.wrap(
		func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		},
	)

	if !controller.tryAcquire() {
		t.Fatal("failed to occupy capacity")
	}

	request := httptest.NewRequest(
		http.MethodGet,
		"/search",
		nil,
	)

	rejected := httptest.NewRecorder()
	handler(rejected, request)

	if rejected.Code != http.StatusServiceUnavailable {
		t.Fatal("expected overload rejection")
	}

	controller.release()

	accepted := httptest.NewRecorder()
	handler(accepted, request)

	if accepted.Code != http.StatusOK {
		t.Fatal("capacity did not recover")
	}

	stats := controller.Stats()

	if stats.Active != 0 ||
		stats.Admitted != 2 ||
		stats.Completed != 2 ||
		stats.Rejected != 1 {
		t.Fatalf("incorrect recovery statistics: %+v", stats)
	}
}

func TestAdmissionCancelledBeforeAcquire(t *testing.T) {
	controller := newAdmissionController(1)

	handler := controller.wrap(
		func(w http.ResponseWriter, r *http.Request) {
			t.Error("cancelled handler was executed")
		},
	)

	ctx, cancel := context.WithCancel(
		context.Background(),
	)

	cancel()

	request := httptest.NewRequest(
		http.MethodGet,
		"/search",
		nil,
	).WithContext(ctx)

	recorder := httptest.NewRecorder()

	handler(recorder, request)

	stats := controller.Stats()

	if stats.Admitted != 0 ||
		stats.Cancelled != 1 ||
		stats.Active != 0 {
		t.Fatalf("incorrect cancellation statistics: %+v", stats)
	}
}

func TestAdmissionCancelledDuringExecution(t *testing.T) {
	controller := newAdmissionController(1)

	ctx, cancel := context.WithCancel(
		context.Background(),
	)

	defer cancel()

	handler := controller.wrap(
		func(w http.ResponseWriter, r *http.Request) {
			cancel()
		},
	)

	request := httptest.NewRequest(
		http.MethodGet,
		"/search",
		nil,
	).WithContext(ctx)

	handler(httptest.NewRecorder(), request)

	stats := controller.Stats()

	if stats.Admitted != 1 ||
		stats.Completed != 1 ||
		stats.Cancelled != 1 ||
		stats.Active != 0 {
		t.Fatalf("incorrect cancellation statistics: %+v", stats)
	}
}

func TestAdmissionPanicRecovery(t *testing.T) {
	controller := newAdmissionController(1)

	handler := controller.wrap(
		func(w http.ResponseWriter, r *http.Request) {
			panic("test panic")
		},
	)

	func() {
		defer func() {
			if recover() == nil {
				t.Error("expected panic")
			}
		}()

		handler(
			httptest.NewRecorder(),
			httptest.NewRequest(
				http.MethodGet,
				"/search",
				nil,
			),
		)
	}()

	if controller.Stats().Active != 0 {
		t.Fatal("permit leaked after panic")
	}

	if !controller.tryAcquire() {
		t.Fatal("permit was not released")
	}

	controller.release()
}

func TestAdmissionConcurrentLimit(t *testing.T) {
	const capacity = 8
	const workers = 128

	controller := newAdmissionController(capacity)

	start := make(chan struct{})
	release := make(chan struct{})

	var wg sync.WaitGroup
	var accepted atomic.Int64
	var rejected atomic.Int64

	attempted := make(chan struct{}, workers)

	for i := 0; i < workers; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			<-start

			if !controller.tryAcquire() {
				rejected.Add(1)
				attempted <- struct{}{}
				return
			}

			accepted.Add(1)
			attempted <- struct{}{}

			<-release

			controller.release()
		}()
	}

	close(start)

	for i := 0; i < workers; i++ {
		<-attempted
	}

	during := controller.Stats()

	close(release)
	wg.Wait()

	if accepted.Load() != capacity {
		t.Fatalf("incorrect accepted count: %d", accepted.Load())
	}

	if rejected.Load() != workers-capacity {
		t.Fatalf("incorrect rejected count: %d", rejected.Load())
	}

	if during.Active != capacity ||
		during.Peak != capacity {
		t.Fatalf("incorrect concurrency statistics: %+v", during)
	}

	stats := controller.Stats()

	if stats.Active != 0 ||
		stats.Completed != capacity ||
		stats.Admitted != capacity ||
		stats.Rejected != workers-capacity {
		t.Fatalf("incorrect final statistics: %+v", stats)
	}
}

func TestServerOverloadProtection(t *testing.T) {
	cfg := DefaultConfig()
	cfg.MaxConcurrentSearches = 1

	s, err := New(createTestEngine(t), cfg)
	if err != nil {
		t.Fatal(err)
	}

	if !s.admission.tryAcquire() {
		t.Fatal("failed to occupy search capacity")
	}

	defer s.admission.release()

	recorder := performRequest(
		s,
		http.MethodGet,
		"/search?q=go",
	)

	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatal("expected search overload rejection")
	}

	for _, path := range []string{
		"/health",
		"/ready",
		"/stats",
		"/metrics",
	} {
		recorder := performRequest(
			s,
			http.MethodGet,
			path,
		)

		if recorder.Code != http.StatusOK {
			t.Errorf("%s unavailable during overload", path)
		}
	}
}

func TestAdmissionMetrics(t *testing.T) {
	s := createTestServer(t)

	for i := 0; i < 5; i++ {
		recorder := performRequest(
			s,
			http.MethodGet,
			"/search?q=go",
		)

		if recorder.Code != http.StatusOK {
			t.Fatal(recorder.Body.String())
		}
	}

	recorder := performRequest(
		s,
		http.MethodGet,
		"/metrics",
	)

	if recorder.Code != http.StatusOK {
		t.Fatal("metrics endpoint failed")
	}

	stats := decodeResponse[AdmissionStats](
		t,
		recorder,
	)

	if stats.Capacity != 128 ||
		stats.Active != 0 ||
		stats.Peak != 1 ||
		stats.Admitted != 5 ||
		stats.Completed != 5 ||
		stats.Rejected != 0 ||
		stats.Cancelled != 0 {
		t.Fatalf("incorrect metrics: %+v", stats)
	}
}

func BenchmarkAdmissionAcquireRelease(b *testing.B) {
	controller := newAdmissionController(128)

	b.ReportAllocs()

	for b.Loop() {
		if !controller.tryAcquire() {
			b.Fatal("unexpected rejection")
		}

		controller.release()
	}
}

func BenchmarkAdmissionParallel(b *testing.B) {
	controller := newAdmissionController(128)

	b.ReportAllocs()
	b.ResetTimer()

	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			if controller.tryAcquire() {
				controller.release()
			}
		}
	})

	b.StopTimer()

	stats := controller.Stats()

	b.ReportMetric(
		float64(stats.Rejected),
		"rejected",
	)

	b.ReportMetric(
		float64(stats.Admitted)/b.Elapsed().Seconds(),
		"admitted/sec",
	)
}
