package codeforces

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
	defaultBaseURL  = "https://codeforces.com"
	statusPageSize  = 1000
	defaultPageWait = time.Second
)

type Client struct {
	HTTP     *http.Client
	BaseURL  string
	PageWait *time.Duration
}

type Request struct{ Handles string }
type Response struct {
	Status  string
	Comment string
	Result  []User
}

// User 对应 user.info 返回的用户资料。指针字段保留缺失值与零值的区别。
type User struct {
	Handle                  string  `json:"handle"`
	Email                   *string `json:"email"`
	VkId                    *string `json:"vkId"`
	OpenId                  *string `json:"openId"`
	FirstName               *string `json:"firstName"`
	LastName                *string `json:"lastName"`
	Country                 *string `json:"country"`
	City                    *string `json:"city"`
	Organization            *string `json:"organization"`
	Contribution            int     `json:"contribution"`
	Rank                    *string `json:"rank"`
	Rating                  *int    `json:"rating"`
	MaxRank                 *string `json:"maxRank"`
	MaxRating               *int    `json:"maxRating"`
	LastOnlineTimeSeconds   int64   `json:"lastOnlineTimeSeconds"`
	RegistrationTimeSeconds int64   `json:"registrationTimeSeconds"`
	FriendOfCount           int     `json:"friendOfCount"`
	Avatar                  string  `json:"avatar"`
	TitlePhoto              string  `json:"titlePhoto"`
}

// StatusResponse 对应 user.status 接口响应。
type StatusResponse struct {
	Status  string       `json:"status"`
	Comment string       `json:"comment"`
	Result  []Submission `json:"result"`
}

// Submission 保留聚合题目完成状态所需的提交字段。
type Submission struct {
	ID                  int64       `json:"id"`
	ContestID           *int        `json:"contestId"`
	CreationTimeSeconds int64       `json:"creationTimeSeconds"`
	Problem             ProblemInfo `json:"problem"`
	Verdict             *string     `json:"verdict"`
}

// ProblemInfo 对应提交记录中的题目元信息。
type ProblemInfo struct {
	ContestID      *int   `json:"contestId"`
	ProblemsetName string `json:"problemsetName"`
	Index          string `json:"index"`
	Name           string `json:"name"`
}

func (c Client) baseURL() string {
	if c.BaseURL != "" {
		return strings.TrimRight(c.BaseURL, "/")
	}
	return defaultBaseURL
}

func (c Client) pageWait() time.Duration {
	if c.PageWait != nil {
		return *c.PageWait
	}
	return defaultPageWait
}

func (c Client) Fetch(ctx context.Context, h string) (User, error) {
	// 将单个账号编码到 user.info 的 handles 参数中。
	req := Request{Handles: h}
	var r Response
	query := url.Values{"handles": {req.Handles}}
	endpoint := c.baseURL() + "/api/user.info?" + query.Encode()
	// 获取并解码上游响应，传输或解析失败时直接返回错误。
	e := httpfetch.Get(ctx, c.HTTP, endpoint, &r)
	if e != nil {
		return User{}, e
	}
	// 校验业务状态、人数和账号名后，取出唯一用户。
	if r.Status != "OK" || len(r.Result) != 1 || r.Result[0].Handle == "" {
		return User{}, fmt.Errorf("invalid user.info response: %s", r.Comment)
	}
	return r.Result[0], nil
}

// FetchProblemStatuses 分页获取用户全部提交并按题目聚合完成状态。
func (c Client) FetchProblemStatuses(ctx context.Context, h string) ([]problem.Status, error) {
	type agg struct {
		status    problem.Status
		lastSubID int64
	}
	byProblem := map[string]*agg{}
	seenSubs := map[int64]struct{}{}

	for from := 1; ; from += statusPageSize {
		if from > 1 {
			if wait := c.pageWait(); wait > 0 {
				select {
				case <-time.After(wait):
				case <-ctx.Done():
					return nil, ctx.Err()
				}
			}
		}
		query := url.Values{
			"handle": {h},
			"from":   {strconv.Itoa(from)},
			"count":  {strconv.Itoa(statusPageSize)},
		}
		endpoint := c.baseURL() + "/api/user.status?" + query.Encode()
		var r StatusResponse
		if err := httpfetch.Get(ctx, c.HTTP, endpoint, &r); err != nil {
			return nil, err
		}
		if r.Status != "OK" {
			return nil, fmt.Errorf("invalid user.status response: %s", r.Comment)
		}

		for _, sub := range r.Result {
			if _, ok := seenSubs[sub.ID]; ok {
				continue
			}
			seenSubs[sub.ID] = struct{}{}

			pid := submissionProblemID(sub)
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

			submittedAt := time.Unix(sub.CreationTimeSeconds, 0).UTC()
			if entry.status.LastSubmittedAt == nil ||
				submittedAt.After(*entry.status.LastSubmittedAt) ||
				(submittedAt.Equal(*entry.status.LastSubmittedAt) && sub.ID > entry.lastSubID) {
				t := submittedAt
				entry.status.LastSubmittedAt = &t
				entry.lastSubID = sub.ID
				if sub.Verdict != nil {
					v := *sub.Verdict
					entry.status.LastVerdict = &v
				} else {
					entry.status.LastVerdict = nil
				}
			}

			if sub.Verdict != nil && *sub.Verdict == "OK" {
				entry.status.Status = problem.StatusSolved
				if entry.status.SolvedAt == nil || submittedAt.Before(*entry.status.SolvedAt) {
					t := submittedAt
					entry.status.SolvedAt = &t
				}
			}
		}

		if len(r.Result) < statusPageSize {
			break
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

func submissionProblemID(sub Submission) string {
	index := strings.ToUpper(strings.TrimSpace(sub.Problem.Index))
	if index == "" {
		return ""
	}
	contestID := sub.Problem.ContestID
	if contestID == nil {
		contestID = sub.ContestID
	}
	if contestID != nil && *contestID > 0 {
		return strconv.Itoa(*contestID) + index
	}
	if name := strings.ToLower(strings.TrimSpace(sub.Problem.ProblemsetName)); name != "" {
		return name + ":" + index
	}
	return index
}
