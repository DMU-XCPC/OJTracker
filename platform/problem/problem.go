package problem

import (
	"strings"
	"time"
)

const (
	StatusSolved      = "solved"
	StatusAttempted   = "attempted"
	StatusUnattempted = "unattempted"
)

// Status 表示单个用户在某平台上对某道题目的完成状态。
type Status struct {
	ProblemID       string     `json:"problem_id"`
	Status          string     `json:"status"`
	Attempts        int        `json:"attempts"`
	LastVerdict     *string    `json:"last_verdict"`
	SolvedAt        *time.Time `json:"solved_at"`
	LastSubmittedAt *time.Time `json:"last_submitted_at"`
}

// NormalizeID 规范化不同平台的题目编号格式，便于查询匹配。
func NormalizeID(platform, id string) string {
	id = strings.TrimSpace(id)
	if id == "" {
		return ""
	}
	switch platform {
	case "codeforces":
		if prefix, suffix, ok := strings.Cut(id, ":"); ok {
			return strings.ToLower(strings.TrimSpace(prefix)) + ":" + strings.ToUpper(strings.TrimSpace(suffix))
		}
		return strings.ToUpper(strings.ReplaceAll(id, "/", ""))
	case "atcoder":
		return strings.ToLower(id)
	default:
		return id
	}
}
