package api

import (
	"errors"
	"net/http"
	"strings"

	"gorm.io/gorm"

	"ojtracker/internal/sqlite"
	"ojtracker/platform/problem"
)

func (s *Handler) lookupBoundAccount(w http.ResponseWriter, r *http.Request) (sqlite.Account, bool) {
	p := r.PathValue("platform")
	if !supported(p) {
		fail(w, http.StatusBadRequest, "unknown platform")
		return sqlite.Account{}, false
	}
	db := s.db.WithContext(r.Context())
	account, err := sqlite.FindAccount(db, r.PathValue("id"), p)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		fail(w, http.StatusNotFound, "user_not_found")
		return sqlite.Account{}, false
	}
	if err != nil {
		dbError(w, err)
		return sqlite.Account{}, false
	}
	if account.Handle == "" {
		fail(w, http.StatusNotFound, "platform_not_bound")
		return sqlite.Account{}, false
	}
	return account, true
}

func (s *Handler) problems(w http.ResponseWriter, r *http.Request) {
	account, ok := s.lookupBoundAccount(w, r)
	if !ok {
		return
	}

	q := r.URL.Query()
	rawIDs := strings.TrimSpace(q.Get("ids"))
	statusFilter := strings.TrimSpace(q.Get("status"))
	if statusFilter != "" {
		valid := statusFilter == problem.StatusSolved ||
			statusFilter == problem.StatusAttempted ||
			(rawIDs != "" && statusFilter == problem.StatusUnattempted)
		if !valid {
			fail(w, http.StatusBadRequest, "invalid status")
			return
		}
	}

	var requestedIDs []string
	if rawIDs != "" {
		seen := map[string]struct{}{}
		for _, part := range strings.Split(rawIDs, ",") {
			pid := problem.NormalizeID(account.Platform, part)
			if pid == "" {
				continue
			}
			if _, exists := seen[pid]; exists {
				continue
			}
			seen[pid] = struct{}{}
			requestedIDs = append(requestedIDs, pid)
		}
		if len(requestedIDs) == 0 {
			fail(w, http.StatusBadRequest, "invalid ids")
			return
		}
	}

	db := s.db.WithContext(r.Context())
	sync, err := sqlite.GetProblemSync(db, account.UserID, account.Platform)
	if err != nil {
		dbError(w, err)
		return
	}
	solvedCount, attemptedCount, err := sqlite.CountProblemStatuses(db, account.UserID, account.Platform)
	if err != nil {
		dbError(w, err)
		return
	}

	var items []sqlite.ProblemStatus
	if len(requestedIDs) > 0 {
		rows, err := sqlite.ListProblemStatuses(db, account.UserID, account.Platform, "", requestedIDs)
		if err != nil {
			dbError(w, err)
			return
		}
		byID := make(map[string]sqlite.ProblemStatus, len(rows))
		for _, row := range rows {
			byID[row.ProblemID] = row
		}
		items = make([]sqlite.ProblemStatus, 0, len(requestedIDs))
		for _, pid := range requestedIDs {
			item, found := byID[pid]
			if !found {
				item = sqlite.ProblemStatus{
					ProblemID: pid,
					Status:    problem.StatusUnattempted,
				}
			}
			if statusFilter == "" || item.Status == statusFilter {
				items = append(items, item)
			}
		}
	} else {
		rows, err := sqlite.ListProblemStatuses(db, account.UserID, account.Platform, statusFilter, nil)
		if err != nil {
			dbError(w, err)
			return
		}
		if rows == nil {
			rows = []sqlite.ProblemStatus{}
		}
		items = rows
	}

	respond(w, http.StatusOK, map[string]any{
		"platform":        account.Platform,
		"handle":          account.Handle,
		"solved_count":    solvedCount,
		"attempted_count": attemptedCount,
		"problems":        items,
		"updated_at":      sync.UpdatedAt,
		"last_error":      sync.LastError,
	})
}

func (s *Handler) problemStatus(w http.ResponseWriter, r *http.Request) {
	account, ok := s.lookupBoundAccount(w, r)
	if !ok {
		return
	}

	pid := problem.NormalizeID(account.Platform, r.PathValue("problem_id"))
	if pid == "" {
		fail(w, http.StatusBadRequest, "invalid problem_id")
		return
	}

	db := s.db.WithContext(r.Context())
	sync, err := sqlite.GetProblemSync(db, account.UserID, account.Platform)
	if err != nil {
		dbError(w, err)
		return
	}
	item, found, err := sqlite.FindProblemStatus(db, account.UserID, account.Platform, pid)
	if err != nil {
		dbError(w, err)
		return
	}
	if !found {
		item = sqlite.ProblemStatus{
			ProblemID: pid,
			Status:    problem.StatusUnattempted,
		}
	}

	respond(w, http.StatusOK, map[string]any{
		"platform":   account.Platform,
		"handle":     account.Handle,
		"problem":    item,
		"updated_at": sync.UpdatedAt,
		"last_error": sync.LastError,
	})
}
