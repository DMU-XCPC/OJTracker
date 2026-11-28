package sqlite

import (
	"errors"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func hasBindingRevision(tx *gorm.DB, binding Account) (bool, error) {
	var count int64
	err := tx.Model(&Account{}).
		Where("user_id = ? AND platform = ? AND revision = ?", binding.UserID, binding.Platform, binding.Revision).
		Count(&count).Error
	return count > 0, err
}

// ReplaceProblemStatuses 仅在绑定版本未变化时全量替换题目状态并更新同步时间。
func ReplaceProblemStatuses(db *gorm.DB, binding Account, statuses []ProblemStatus, updatedAt string) (bool, error) {
	var updated bool
	err := db.Transaction(func(tx *gorm.DB) error {
		ok, err := hasBindingRevision(tx, binding)
		if err != nil || !ok {
			return err
		}
		if err := tx.Where("user_id = ? AND platform = ?", binding.UserID, binding.Platform).Delete(&ProblemStatus{}).Error; err != nil {
			return err
		}
		if len(statuses) > 0 {
			if err := tx.CreateInBatches(&statuses, 500).Error; err != nil {
				return err
			}
		}
		sync := ProblemSync{
			UserID:    binding.UserID,
			Platform:  binding.Platform,
			UpdatedAt: &updatedAt,
			LastError: nil,
		}
		upsert := clause.OnConflict{
			Columns:   []clause.Column{{Name: "user_id"}, {Name: "platform"}},
			DoUpdates: clause.AssignmentColumns([]string{"updated_at", "last_error"}),
		}
		if err := tx.Clauses(upsert).Create(&sync).Error; err != nil {
			return err
		}
		updated = true
		return nil
	})
	return updated, err
}

// RecordProblemSyncError 仅在绑定版本未变化时记录同步错误，保留已有题目状态与上次成功时间。
func RecordProblemSyncError(db *gorm.DB, binding Account, errMsg string) (bool, error) {
	var updated bool
	err := db.Transaction(func(tx *gorm.DB) error {
		ok, err := hasBindingRevision(tx, binding)
		if err != nil || !ok {
			return err
		}
		sync := ProblemSync{
			UserID:    binding.UserID,
			Platform:  binding.Platform,
			LastError: &errMsg,
		}
		upsert := clause.OnConflict{
			Columns:   []clause.Column{{Name: "user_id"}, {Name: "platform"}},
			DoUpdates: clause.AssignmentColumns([]string{"last_error"}),
		}
		if err := tx.Clauses(upsert).Create(&sync).Error; err != nil {
			return err
		}
		updated = true
		return nil
	})
	return updated, err
}

// GetProblemSync 读取最近一次题目状态同步元信息；未同步时返回零值。
func GetProblemSync(db *gorm.DB, userID, platform string) (ProblemSync, error) {
	var sync ProblemSync
	err := db.Where("user_id = ? AND platform = ?", userID, platform).Take(&sync).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ProblemSync{}, nil
	}
	return sync, err
}

// CountProblemStatuses 统计某绑定下已通过与尝试中的题目数量。
func CountProblemStatuses(db *gorm.DB, userID, platform string) (solved int64, attempted int64, err error) {
	type row struct {
		Status string
		Count  int64
	}
	var rows []row
	err = db.Model(&ProblemStatus{}).
		Select("status, COUNT(*) AS count").
		Where("user_id = ? AND platform = ?", userID, platform).
		Group("status").
		Scan(&rows).Error
	if err != nil {
		return 0, 0, err
	}
	for _, r := range rows {
		switch r.Status {
		case "solved":
			solved = r.Count
		case "attempted":
			attempted = r.Count
		}
	}
	return solved, attempted, nil
}

// ListProblemStatuses 查询某绑定下的题目完成状态，支持按状态和题目 ID 列表过滤。
func ListProblemStatuses(db *gorm.DB, userID, platform, status string, problemIDs []string) ([]ProblemStatus, error) {
	query := db.Where("user_id = ? AND platform = ?", userID, platform)
	if status != "" {
		query = query.Where("status = ?", status)
	}
	if len(problemIDs) > 0 {
		query = query.Where("problem_id IN ?", problemIDs)
	}
	var out []ProblemStatus
	err := query.Order("problem_id").Find(&out).Error
	return out, err
}

// FindProblemStatus 查询单道题目的完成状态；未提交过时 found 为 false。
func FindProblemStatus(db *gorm.DB, userID, platform, problemID string) (ProblemStatus, bool, error) {
	var out ProblemStatus
	err := db.Where("user_id = ? AND platform = ? AND problem_id = ?", userID, platform, problemID).Take(&out).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ProblemStatus{}, false, nil
	}
	if err != nil {
		return ProblemStatus{}, false, err
	}
	return out, true, nil
}
