package sqlite

import "encoding/json"

// User 的 ID 在改名和更换绑定后保持稳定。
type User struct {
	ID   string `gorm:"primaryKey" json:"id"`
	Name string `json:"name"`
}

// Account 与既有 accounts 表对应。版本字段只用于并发写入校验。
type Account struct {
	UserID   string          `gorm:"primaryKey" json:"-"`
	Platform string          `gorm:"primaryKey" json:"platform"`
	Handle   string          `json:"handle"`
	Revision string          `json:"-"`
	Profile  json.RawMessage `gorm:"serializer:json" json:"profile"`
	Updated  *string         `gorm:"column:updated_at" json:"updated_at"`
	Error    *string         `gorm:"column:last_error" json:"last_error"`
}

// ProblemStatus 保存用户在指定平台上的单题完成状态快照。
type ProblemStatus struct {
	UserID          string  `gorm:"primaryKey" json:"-"`
	Platform        string  `gorm:"primaryKey" json:"-"`
	ProblemID       string  `gorm:"primaryKey" json:"problem_id"`
	Status          string  `json:"status"`
	Attempts        int     `json:"attempts"`
	LastVerdict     *string `json:"last_verdict"`
	SolvedAt        *string `json:"solved_at"`
	LastSubmittedAt *string `json:"last_submitted_at"`
}

func (ProblemStatus) TableName() string { return "problem_statuses" }

// ProblemSync 记录某绑定最近一次题目完成状态的同步时间与错误信息。
type ProblemSync struct {
	UserID    string  `gorm:"primaryKey" json:"-"`
	Platform  string  `gorm:"primaryKey" json:"-"`
	UpdatedAt *string `json:"updated_at"`
	LastError *string `json:"last_error"`
}

func (ProblemSync) TableName() string { return "problem_syncs" }
