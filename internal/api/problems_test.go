package api_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"ojtracker/internal/api"
	"ojtracker/internal/refresh"
	"ojtracker/internal/sqlite"
	"ojtracker/platform"
	"ojtracker/platform/atcoder"
	"ojtracker/platform/codeforces"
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

func TestProblemStatusEndToEnd(t *testing.T) {
	var failCFProblems atomic.Bool

	cfClient := newHandlerClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/user.info":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": "OK",
				"result": []map[string]any{{"handle": r.URL.Query().Get("handles")}},
			})
		case "/api/user.status":
			if failCFProblems.Load() {
				http.Error(w, "unavailable", http.StatusServiceUnavailable)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": "OK",
				"result": []map[string]any{
					{
						"id":                  2,
						"contestId":           1900,
						"creationTimeSeconds": 1700000200,
						"problem":             map[string]any{"contestId": 1900, "index": "A"},
						"verdict":             "OK",
					},
					{
						"id":                  1,
						"contestId":           1900,
						"creationTimeSeconds": 1700000100,
						"problem":             map[string]any{"contestId": 1900, "index": "B"},
						"verdict":             "WRONG_ANSWER",
					},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))

	acClient := newHandlerClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/users/ac_demo/history/json":
			_ = json.NewEncoder(w).Encode([]any{})
		case "/atcoder/atcoder-api/v3/user/submissions":
			_ = json.NewEncoder(w).Encode([]map[string]any{
				{
					"id":           10,
					"epoch_second": 1700000300,
					"problem_id":   "abc380_a",
					"contest_id":   "abc380",
					"user_id":      "ac_demo",
					"result":       "AC",
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))

	db, err := sqlite.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	defer sqlite.Close(db)

	zero := time.Duration(0)
	clients := platform.Clients{
		Codeforces: codeforces.Client{HTTP: cfClient, BaseURL: "https://codeforces.test", PageWait: &zero},
		AtCoder:    atcoder.Client{HTTP: acClient, BaseURL: "https://atcoder.test", ProblemsBaseURL: "https://kenkoooo.test", PageWait: &zero},
	}
	updater := refresh.NewUpdater(db, clients, time.Millisecond)
	handler := api.NewHandler(db, updater)

	doJSON := func(method, path string, body any) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&buf).Encode(body)
		}
		req := httptest.NewRequest(method, path, &buf)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	// 1. Create user
	rec := doJSON("POST", "/users", map[string]string{"name": "Dust"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create user: %d %s", rec.Code, rec.Body.String())
	}
	var user sqlite.User
	_ = json.Unmarshal(rec.Body.Bytes(), &user)

	// 2. Query unbound platform -> 404 platform_not_bound
	rec = doJSON("GET", "/users/"+user.ID+"/accounts/codeforces/problems", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unbound problems: got %d, want 404", rec.Code)
	}

	// 3. Bind both platforms
	if rec = doJSON("PUT", "/users/"+user.ID+"/accounts/codeforces", map[string]string{"handle": "cf_demo"}); rec.Code != http.StatusNoContent {
		t.Fatalf("bind cf: %d %s", rec.Code, rec.Body.String())
	}
	if rec = doJSON("PUT", "/users/"+user.ID+"/accounts/atcoder", map[string]string{"handle": "ac_demo"}); rec.Code != http.StatusNoContent {
		t.Fatalf("bind ac: %d %s", rec.Code, rec.Body.String())
	}

	// 4. Refresh user
	rec = doJSON("POST", "/users/"+user.ID+"/refresh", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("refresh: %d %s", rec.Code, rec.Body.String())
	}

	// 5. Query Codeforces problems with batch ids (including normalization & unattempted)
	rec = doJSON("GET", "/users/"+user.ID+"/accounts/codeforces/problems?ids=1900a,1900/b,9999C", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("cf problems: %d %s", rec.Code, rec.Body.String())
	}
	var cfResp struct {
		SolvedCount    int                    `json:"solved_count"`
		AttemptedCount int                    `json:"attempted_count"`
		Problems       []sqlite.ProblemStatus `json:"problems"`
		UpdatedAt      *string                `json:"updated_at"`
		LastError      *string                `json:"last_error"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &cfResp)
	if cfResp.SolvedCount != 1 || cfResp.AttemptedCount != 1 || cfResp.UpdatedAt == nil || cfResp.LastError != nil {
		t.Fatalf("unexpected cfResp: %+v", cfResp)
	}
	if len(cfResp.Problems) != 3 ||
		cfResp.Problems[0].ProblemID != "1900A" || cfResp.Problems[0].Status != "solved" ||
		cfResp.Problems[1].ProblemID != "1900B" || cfResp.Problems[1].Status != "attempted" ||
		cfResp.Problems[2].ProblemID != "9999C" || cfResp.Problems[2].Status != "unattempted" {
		t.Fatalf("unexpected cfResp.Problems: %+v", cfResp.Problems)
	}

	// 6. Query single AtCoder problem (case-insensitive normalization)
	rec = doJSON("GET", "/users/"+user.ID+"/accounts/atcoder/problems/ABC380_A", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("ac single problem: %d %s", rec.Code, rec.Body.String())
	}
	var acSingle struct {
		Problem sqlite.ProblemStatus `json:"problem"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &acSingle)
	if acSingle.Problem.ProblemID != "abc380_a" || acSingle.Problem.Status != "solved" {
		t.Fatalf("unexpected acSingle: %+v", acSingle)
	}

	// 7. Simulate Codeforces problems upstream failure -> 502, keeps previous solved problem, records last_error
	failCFProblems.Store(true)
	rec = doJSON("POST", "/users/"+user.ID+"/refresh", nil)
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("expected 502 on cf problems failure, got %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON("GET", "/users/"+user.ID+"/accounts/codeforces/problems/1900A", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("cf single after failure: %d", rec.Code)
	}
	var cfAfterFail struct {
		Problem   sqlite.ProblemStatus `json:"problem"`
		UpdatedAt *string              `json:"updated_at"`
		LastError *string              `json:"last_error"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &cfAfterFail)
	if cfAfterFail.Problem.Status != "solved" || cfAfterFail.UpdatedAt == nil || cfAfterFail.LastError == nil {
		t.Fatalf("expected preserved status and recorded last_error, got %+v", cfAfterFail)
	}

	// 8. Rebind Codeforces to a new handle -> old problem statuses cleared
	if rec = doJSON("PUT", "/users/"+user.ID+"/accounts/codeforces", map[string]string{"handle": "cf_other"}); rec.Code != http.StatusNoContent {
		t.Fatalf("rebind cf: %d", rec.Code)
	}
	rec = doJSON("GET", "/users/"+user.ID+"/accounts/codeforces/problems", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("cf problems after rebind: %d", rec.Code)
	}
	var cfCleared struct {
		SolvedCount int                    `json:"solved_count"`
		Problems    []sqlite.ProblemStatus `json:"problems"`
		UpdatedAt   *string                `json:"updated_at"`
		LastError   *string                `json:"last_error"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &cfCleared)
	if cfCleared.SolvedCount != 0 || len(cfCleared.Problems) != 0 || cfCleared.UpdatedAt != nil || cfCleared.LastError != nil {
		t.Fatalf("expected cleared problem cache after handle change, got %+v", cfCleared)
	}
}
