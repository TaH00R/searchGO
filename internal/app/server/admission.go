package server

import (
	"net/http"
	"sync/atomic"
)

type AdmissionController struct {
	permits   chan struct{}
	admitted  atomic.Uint64
	rejected  atomic.Uint64
	completed atomic.Uint64
	cancelled atomic.Uint64
	active    atomic.Int64
	peak      atomic.Int64
}

type AdmissionStats struct {
	Capacity  int    `json:"capacity"`
	Active    int64  `json:"active"`
	Peak      int64  `json:"peak"`
	Admitted  uint64 `json:"admitted"`
	Rejected  uint64 `json:"rejected"`
	Completed uint64 `json:"completed"`
	Cancelled uint64 `json:"cancelled"`
}

func newAdmissionController(
	capacity int,
) *AdmissionController {
	return &AdmissionController{
		permits: make(chan struct{}, capacity),
	}
}

func (a *AdmissionController) tryAcquire() bool {
	select {
	case a.permits <- struct{}{}:
		a.admitted.Add(1)

		active := a.active.Add(1)

		for {
			peak := a.peak.Load()

			if active <= peak {
				break
			}

			if a.peak.CompareAndSwap(peak, active) {
				break
			}
		}

		return true

	default:
		a.rejected.Add(1)
		return false
	}
}

func (a *AdmissionController) release() {
	a.active.Add(-1)
	a.completed.Add(1)

	<-a.permits
}

func (a *AdmissionController) Stats() AdmissionStats {
	return AdmissionStats{
		Capacity:  cap(a.permits),
		Active:    a.active.Load(),
		Peak:      a.peak.Load(),
		Admitted:  a.admitted.Load(),
		Rejected:  a.rejected.Load(),
		Completed: a.completed.Load(),
		Cancelled: a.cancelled.Load(),
	}
}

func (a *AdmissionController) wrap(
	next http.HandlerFunc,
) http.HandlerFunc {
	return func(
		w http.ResponseWriter,
		r *http.Request,
	) {
		if r.Context().Err() != nil {
			a.cancelled.Add(1)
			return
		}

		if !a.tryAcquire() {
			w.Header().Set("Retry-After", "1")

			writeError(
				w,
				http.StatusServiceUnavailable,
				"search capacity exhausted",
			)

			return
		}

		defer a.release()

		defer func() {
			if r.Context().Err() != nil {
				a.cancelled.Add(1)
			}
		}()

		if r.Context().Err() != nil {
			return
		}

		next(w, r)
	}
}

func (s *Server) handleMetrics(
	w http.ResponseWriter,
	r *http.Request,
) {
	writeJSON(
		w,
		http.StatusOK,
		s.admission.Stats(),
	)
}
