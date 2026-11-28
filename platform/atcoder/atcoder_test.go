package atcoder

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"ojtracker/platform/problem"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func newHandlerClient(h http.Handler) *http.Client {
	return &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, r)
			return rec.Result(), nil
		}),
	}
}

func TestFetchProblemStatusesPagination(t *testing.T) {
	requests := 0
	httpClient := newHandlerClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/atcoder/atcoder-api/v3/user/submissions" {
			http.NotFound(w, r)
			return
		}
		if r.URL.Query().Get("user") != "ac_demo" {
			http.Error(w, "unexpected user", http.StatusBadRequest)
			return
		}
		fromSec, err := strconv.ParseInt(r.URL.Query().Get("from_second"), 10, 64)
		if err != nil {
			http.Error(w, "bad from_second", http.StatusBadRequest)
			return
		}
		requests++
		if fromSec == 0 {
			// Return full page of 500 submissions ending at epoch 2000.
			batch := make([]Submission, 0, submissionsPageSize)
			for i := 0; i < submissionsPageSize; i++ {
				batch = append(batch, Submission{
					ID:          int64(i + 1),
					EpochSecond: int64(1501 + i),
					ProblemID:   "abc380_a",
					Result:      "WA",
				})
			}
			_ = json.NewEncoder(w).Encode(batch)
			return
		}
		// Second page overlaps with last submission (ID 500 at epoch 2000) and adds AC + another attempted problem.
		batch := []Submission{
			{ID: 500, EpochSecond: 2000, ProblemID: "abc380_a", Result: "WA"},
			{ID: 501, EpochSecond: 2010, ProblemID: "abc380_a", Result: "AC"},
			{ID: 502, EpochSecond: 2020, ProblemID: "abc380_b", Result: "TLE"},
		}
		_ = json.NewEncoder(w).Encode(batch)
	}))

	zero := time.Duration(0)
	client := Client{HTTP: httpClient, ProblemsBaseURL: "https://kenkoooo.test", PageWait: &zero}
	statuses, err := client.FetchProblemStatuses(context.Background(), "ac_demo")
	if err != nil {
		t.Fatalf("FetchProblemStatuses: %v", err)
	}
	if requests != 2 {
		t.Fatalf("got %d requests, want 2", requests)
	}
	if len(statuses) != 2 {
		t.Fatalf("got %d statuses, want 2", len(statuses))
	}

	sA := statuses[0]
	if sA.ProblemID != "abc380_a" || sA.Status != problem.StatusSolved || sA.Attempts != 501 {
		t.Fatalf("unexpected abc380_a: %+v", sA)
	}
	if sA.SolvedAt == nil || sA.SolvedAt.Unix() != 2010 {
		t.Fatalf("unexpected abc380_a SolvedAt: %v", sA.SolvedAt)
	}
	if sA.LastVerdict == nil || *sA.LastVerdict != "AC" {
		t.Fatalf("unexpected abc380_a LastVerdict: %v", sA.LastVerdict)
	}

	sB := statuses[1]
	if sB.ProblemID != "abc380_b" || sB.Status != problem.StatusAttempted || sB.Attempts != 1 || sB.SolvedAt != nil {
		t.Fatalf("unexpected abc380_b: %+v", sB)
	}
}
