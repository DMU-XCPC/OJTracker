package atcoder

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"ojtracker/platform/internal/httpfetch"
	"ojtracker/platform/problem"
)

const (
	defaultBaseURL         = "https://atcoder.jp"
	defaultProblemsBaseURL = "https://kenkoooo.com"
	submissionsPageSize    = 500
	defaultPageWait        = time.Second
)

type Client struct {
	HTTP            *http.Client
	BaseURL         string
	ProblemsBaseURL string
	PageWait        *time.Duration
}

type Request struct{ Handle string }

// Contest 保留竞赛历史接口的原始字段名。
type Contest struct {
	IsRated           bool
	NewRating         int
	OldRating         int
	Place             int
	ContestScreenName string
	EndTime           time.Time
}
type Response []Contest

// Snapshot 汇总计分比赛；没有计分记录时，评分和最近比赛均为 nil。
type Snapshot struct {
	Handle        string   `json:"handle"`
	Rating        *int     `json:"rating"`
	MaxRating     *int     `json:"maxRating"`
	RatedContests int      `json:"ratedContests"`
	LatestContest *Contest `json:"latestContest"`
}

// Submission 对应 AtCoder Problems v3 API 返回的单条提交记录。
type Submission struct {
	ID          int64  `json:"id"`
	EpochSecond int64  `json:"epoch_second"`
	ProblemID   string `json:"problem_id"`
	ContestID   string `json:"contest_id"`
	UserID      string `json:"user_id"`
	Result      string `json:"result"`
}

func (c Client) baseURL() string {
	if c.BaseURL != "" {
		return strings.TrimRight(c.BaseURL, "/")
	}
	return defaultBaseURL
}

func (c Client) problemsBaseURL() string {
	if c.ProblemsBaseURL != "" {
		return strings.TrimRight(c.ProblemsBaseURL, "/")
	}
	return defaultProblemsBaseURL
}

func (c Client) pageWait() time.Duration {
	if c.PageWait != nil {
		return *c.PageWait
	}
	return defaultPageWait
}

func (c Client) Fetch(ctx context.Context, h string) (Snapshot, error) {
	// 将账号编码为 URL 路径段并请求比赛历史。
	req := Request{Handle: h}
	var history Response
	e := httpfetch.Get(ctx, c.HTTP, c.baseURL()+"/users/"+url.PathEscape(req.Handle)+"/history/json", &history)
	if e != nil {
		return Snapshot{}, e
	}
	// null 表示缺少历史，空数组则是有效的空记录。
	if history == nil {
		return Snapshot{}, fmt.Errorf("missing history")
	}
	var latest *Contest
	var peak *int
	count := 0
	// 按结束时间判断最近一场，避免依赖上游返回的排列顺序。
	for i := range history {
		r := &history[i]
		// 仅计分比赛参与场次和评分统计。
		if !r.IsRated {
			continue
		}
		count++
		// 按结束时间更新最近一场计分比赛。
		if latest == nil || r.EndTime.After(latest.EndTime) {
			latest = r
		}
		// 单独维护历次赛后评分的最大值。
		if peak == nil || r.NewRating > *peak {
			peak = &r.NewRating
		}
	}
	// 组装摘要，保留无计分比赛时的可空字段。
	p := Snapshot{
		Handle:        h,
		MaxRating:     peak,
		RatedContests: count,
		LatestContest: latest,
	}
	// 当前评分取最近一场计分比赛的赛后分。
	if latest != nil {
		p.Rating = &latest.NewRating
	}
	return p, nil
}

// FetchProblemStatuses 通过 AtCoder Problems API 分页获取用户提交并按题目聚合完成状态。
func (c Client) FetchProblemStatuses(ctx context.Context, h string) ([]problem.Status, error) {
	type agg struct {
		status    problem.Status
		lastSubID int64
	}
	byProblem := map[string]*agg{}
	seenSubs := map[int64]struct{}{}

	var fromSecond int64
	for page := 0; ; page++ {
		if page > 0 {
			if wait := c.pageWait(); wait > 0 {
				select {
				case <-time.After(wait):
				case <-ctx.Done():
					return nil, ctx.Err()
				}
			}
		}
		query := url.Values{
			"user":        {h},
			"from_second": {strconv.FormatInt(fromSecond, 10)},
		}
		endpoint := c.problemsBaseURL() + "/atcoder/atcoder-api/v3/user/submissions?" + query.Encode()
		var batch []Submission
		if err := httpfetch.Get(ctx, c.HTTP, endpoint, &batch); err != nil {
			return nil, err
		}
		if batch == nil {
			return nil, fmt.Errorf("missing submissions")
		}

		maxEpoch := fromSecond
		for _, sub := range batch {
			if sub.EpochSecond > maxEpoch {
				maxEpoch = sub.EpochSecond
			}
			if _, ok := seenSubs[sub.ID]; ok {
				continue
			}
			seenSubs[sub.ID] = struct{}{}

			pid := problem.NormalizeID("atcoder", sub.ProblemID)
			if pid == "" {
				continue
			}
			entry, ok := byProblem[pid]
			if !ok {
				entry = &agg{
					status: problem.Status{
						ProblemID: pid,
						Status:    problem.StatusAttempted,
					},
				}
				byProblem[pid] = entry
			}
			entry.status.Attempts++

			submittedAt := time.Unix(sub.EpochSecond, 0).UTC()
			if entry.status.LastSubmittedAt == nil ||
				submittedAt.After(*entry.status.LastSubmittedAt) ||
				(submittedAt.Equal(*entry.status.LastSubmittedAt) && sub.ID > entry.lastSubID) {
				t := submittedAt
				entry.status.LastSubmittedAt = &t
				entry.lastSubID = sub.ID
				if sub.Result != "" {
					v := sub.Result
					entry.status.LastVerdict = &v
				} else {
					entry.status.LastVerdict = nil
				}
			}

			if sub.Result == "AC" {
				entry.status.Status = problem.StatusSolved
				if entry.status.SolvedAt == nil || submittedAt.Before(*entry.status.SolvedAt) {
					t := submittedAt
					entry.status.SolvedAt = &t
				}
			}
		}

		if len(batch) < submissionsPageSize {
			break
		}
		if maxEpoch > fromSecond {
			fromSecond = maxEpoch
		} else {
			fromSecond = maxEpoch + 1
		}
	}

	out := make([]problem.Status, 0, len(byProblem))
	for _, entry := range byProblem {
		out = append(out, entry.status)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].ProblemID < out[j].ProblemID
	})
	return out, nil
}
