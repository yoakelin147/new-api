package model

import (
	"context"
	"strings"

	"gorm.io/gorm"
)

type SalesPerformanceScope struct {
	Groups                    []string
	Model, Keyword            string
	Start, End, BucketSeconds int64
}

var salesLikeEscape = strings.NewReplacer("!", "!!", "%", "!%", "_", "!_")

// field is a fixed schema column or the dialect's fixed JSON expression.
func (scope SalesPerformanceScope) matchModel(field string) func(*gorm.DB) *gorm.DB {
	return func(db *gorm.DB) *gorm.DB {
		if scope.Model != "" {
			return db.Where(field+" = ?", scope.Model)
		}
		if scope.Keyword != "" {
			return db.Where("LOWER("+field+") LIKE ? ESCAPE '!'", "%"+salesLikeEscape.Replace(scope.Keyword)+"%")
		}
		return db
	}
}

type SalesTaskSummary struct {
	ModelName       string
	BucketTs        int64
	Accepted        int64
	Finished        int64
	Succeeded       int64
	DurationSamples int64
	TotalDuration   int64
}

// GetSalesTaskSummary reads only platform model aggregates, never task payloads or customer fields.
func GetSalesTaskSummary(ctx context.Context, scope SalesPerformanceScope) ([]SalesTaskSummary, error) {
	var rows []SalesTaskSummary
	if len(scope.Groups) == 0 {
		return rows, nil
	}
	db := DB.WithContext(ctx)
	modelName := "JSON_EXTRACT(properties, '$.origin_model_name')"
	switch db.Dialector.Name() {
	case "mysql":
		modelName = "JSON_UNQUOTE(" + modelName + ")"
	case "postgres":
		modelName = "properties->>'origin_model_name'"
	}
	// Both scope filters and the timestamp boundaries apply to each task cohort independently.
	cohort := func(timestamp, columns string, args ...any) *gorm.DB {
		selected := modelName + " AS model_name, " + columns
		query := db.Model(&Task{}).Where(timestamp+" >= ? AND "+timestamp+" < ?", scope.Start, scope.End).
			Where(commonGroupCol+" IN ?", scope.Groups).Scopes(scope.matchModel(modelName)).Group("model_name")
		if scope.BucketSeconds > 0 {
			selected += ", " + timestamp + " - (" + timestamp + " - ?) % ? AS bucket_ts"
			args = append(args, scope.Start, scope.BucketSeconds)
			query = query.Group("bucket_ts")
		}
		return query.Select(selected, args...)
	}
	terminal := cohort("finish_time", `0 AS accepted, COUNT(*) AS finished,
		SUM(CASE WHEN status = ? THEN 1 ELSE 0 END) AS succeeded,
		SUM(CASE WHEN status = ? AND created_at > 0 AND finish_time >= created_at THEN 1 ELSE 0 END) AS duration_samples,
		SUM(CASE WHEN status = ? AND created_at > 0 AND finish_time >= created_at THEN finish_time - created_at ELSE 0 END) AS total_duration`,
		TaskStatusSuccess, TaskStatusSuccess, TaskStatusSuccess).
		Where("status IN ?", []TaskStatus{TaskStatusSuccess, TaskStatusFailure})
	accepted := cohort("created_at", `COUNT(*) AS accepted, 0 AS finished, 0 AS succeeded, 0 AS duration_samples, 0 AS total_duration`)
	columns := `model_name, SUM(accepted) AS accepted, SUM(finished) AS finished, SUM(succeeded) AS succeeded,
		SUM(duration_samples) AS duration_samples, SUM(total_duration) AS total_duration`
	query := db.Table("(? UNION ALL ?) AS samples", accepted, terminal).
		Where("model_name IS NOT NULL AND model_name <> ?", "").Group("model_name")
	if scope.BucketSeconds > 0 {
		columns += ", bucket_ts"
		query = query.Group("bucket_ts")
	}
	err := query.Select(columns).Find(&rows).Error
	return rows, err
}
