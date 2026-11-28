package codeforces

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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

func TestFetchProblemStatuses(t *testing.T) {
	cid1900 := 1900
	cid4 := 4
	wa := "WRONG_ANSWER"
	ok := "OK"
	tle := "TIME_LIMIT_EXCEEDED"

	httpClient := newHandlerClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/user.status" {
			http.NotFound(w, r)
			return
		}
		if r.URL.Query().Get("handle") != "cf_demo" {
			http.Error(w, "unexpected handle", http.StatusBadRequest)
			return
		}
		resp := StatusResponse{
			Status: "OK",
			Result: []Submission{
				// Newer WA after an earlier AC on 1900A -> still solved, earliest AC kept, latest verdict WA.
				{
					ID:                  103,
					ContestID:           &cid1900,
					CreationTimeSeconds: 1700000300,
					Problem:             ProblemInfo{ContestID: &cid1900, Index: "A"},
					Verdict:             &wa,
				},
				// Second AC on 1900A
				{
					ID:                  102,
					ContestID:           &cid1900,
					CreationTimeSeconds: 1700000200,
					Problem:             ProblemInfo{ContestID: &cid1900, Index: "A"},
					Verdict:             &ok,
				},
				// First AC on 1900A
				{
					ID:                  101,
					ContestID:           &cid1900,
					CreationTimeSeconds: 1700000100,
					Problem:             ProblemInfo{ContestID: &cid1900, Index: "A"},
					Verdict:             &ok,
				},
				// Attempted only on 4B
				{
					ID:                  100,
					ContestID:           &cid4,
					CreationTimeSeconds: 1700000050,
					Problem:             ProblemInfo{ContestID: &cid4, Index: "b"},
					Verdict:             &tle,
				},
				// Problemset without contestId
				{
					ID:                  99,
					CreationTimeSeconds: 1700000010,
					Problem:             ProblemInfo{ProblemsetName: "acmsguru", Index: "100"},
					Verdict:             &ok,
				},
			},
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))

	zero := time.Duration(0)
	client := Client{HTTP: httpClient, BaseURL: "https://codeforces.test", PageWait: &zero}
	statuses, err := client.FetchProblemStatuses(context.Background(), "cf_demo")
	if err != nil {
		t.Fatalf("FetchProblemStatuses: %v", err)
	}
	if len(statuses) != 3 {
		t.Fatalf("got %d statuses, want 3: %+v", len(statuses), statuses)
	}

	// Sorted by ProblemID: 1900A, 4B, acmsguru:100
	s1900 := statuses[0]
	if s1900.ProblemID != "1900A" || s1900.Status != problem.StatusSolved || s1900.Attempts != 3 {
		t.Fatalf("unexpected 1900A status: %+v", s1900)
	}
	if s1900.SolvedAt == nil || s1900.SolvedAt.Unix() != 1700000100 {
		t.Fatalf("unexpected 1900A SolvedAt: %v", s1900.SolvedAt)
	}
	if s1900.LastSubmittedAt == nil || s1900.LastSubmittedAt.Unix() != 1700000300 {
		t.Fatalf("unexpected 1900A LastSubmittedAt: %v", s1900.LastSubmittedAt)
	}
	if s1900.LastVerdict == nil || *s1900.LastVerdict != "WRONG_ANSWER" {
		t.Fatalf("unexpected 1900A LastVerdict: %v", s1900.LastVerdict)
	}

	s4B := statuses[1]
	if s4B.ProblemID != "4B" || s4B.Status != problem.StatusAttempted || s4B.Attempts != 1 || s4B.SolvedAt != nil {
		t.Fatalf("unexpected 4B status: %+v", s4B)
	}

	sGuru := statuses[2]
	if sGuru.ProblemID != "acmsguru:100" || sGuru.Status != problem.StatusSolved {
		t.Fatalf("unexpected acmsguru status: %+v", sGuru)
	}
}
