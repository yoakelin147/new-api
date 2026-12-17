package model

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"gorm.io/gorm"
)

// Keep the chart payload bounded even for organizations with many customers.
const agentSeriesLimit = 20

type AgentUsage struct {
	Quota    int64 `json:"quota"`
	Requests int64 `json:"requests"`
	Tokens   int64 `json:"tokens"`
	Output   int64 `json:"output"`
	Seconds  int64 `json:"seconds"`
	Errors   int64 `json:"errors"`
}

func (u *AgentUsage) add(row AgentUsage) {
	u.Quota += row.Quota
	u.Requests += row.Requests
	u.Tokens += row.Tokens
	u.Output += row.Output
	u.Seconds += row.Seconds
	u.Errors += row.Errors
}

type AgentUsageSeries struct {
	Name   string       `json:"name"`
	Other  bool         `json:"other,omitempty"`
	Points []AgentUsage `json:"points"`
	total  int64
}

type AgentDashboard struct {
	Dates        []string            `json:"dates"`
	Starts       []int64             `json:"starts"`
	AsOf         int64               `json:"as_of"`
	Series       []*AgentUsageSeries `json:"series"`
	Today        []int64             `json:"today"`
	Yesterday    [24]int64           `json:"yesterday"`
	ErrorLogging bool                `json:"error_logging"`
	Partial      bool                `json:"partial"`
}

// GetAgentDashboard only accepts the customer scope resolved by agentReportingIDs.
// A missing scope never means all users (unlike a nil UserIDs on a generic log filter).
func GetAgentDashboard(state *LogReadState, ids []int, dimension string, days int, now time.Time) (*AgentDashboard, error) {
	if days != 7 && days != 14 && days != 30 {
		return nil, errors.New("仅支持最近 7、14 或 30 天")
	}
	column, ok := map[string]string{"model": "model_name", "customer": "username", "group": "group"}[dimension]
	if !ok {
		return nil, errors.New("无效的统计维度")
	}
	state = firstLogReadState(state)
	result := &AgentDashboard{
		AsOf: now.Unix(), Series: []*AgentUsageSeries{}, Today: make([]int64, now.Hour()+1),
		ErrorLogging: constant.ErrorLogEnabled && common.LogConsumeEnabled, Partial: !common.LogConsumeEnabled,
	}
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	byDate := make(map[string]int, days)
	for i := 0; i < days; i++ {
		d := midnight.AddDate(0, 0, i-days+1)
		key := d.Format(time.DateOnly)
		byDate[key] = i
		result.Dates = append(result.Dates, key)
		result.Starts = append(result.Starts, d.Unix())
	}
	series := map[string]*AgentUsageSeries{}
	collect := func(rows *sql.Rows) error {
		defer rows.Close()
		for rows.Next() {
			var ts int64
			var name string
			var u AgentUsage
			if err := rows.Scan(&ts, &name, &u.Quota, &u.Requests, &u.Tokens, &u.Output, &u.Seconds, &u.Errors); err != nil {
				return err
			}
			hour := time.Unix(ts, 0).In(now.Location())
			day, ok := byDate[hour.Format(time.DateOnly)]
			if !ok {
				continue
			}
			row := series[name]
			if row == nil {
				row = &AgentUsageSeries{Name: name, Points: make([]AgentUsage, days)}
				series[name] = row
			}
			row.Points[day].add(u)
			row.total += u.Quota
			if day == days-1 && hour.Hour() < len(result.Today) {
				result.Today[hour.Hour()] += u.Quota
			}
			if day == days-2 {
				result.Yesterday[hour.Hour()] += u.Quota
			}
		}
		return rows.Err()
	}
	// Keep SQL parameters below SQLite's conservative limit. ClickHouse accepts
	// larger scopes in one query; avoid scanning the same time range per 500 customers.
	batchSize := 500
	if clickHouseLogs != nil && (clickHouseLogs.fallback == nil || clickHouseLogs.fallback.Dialector.Name() != "sqlite") {
		batchSize = 10000
	}
	for len(ids) > 0 {
		n := min(len(ids), batchSize)
		filter := logFilter{Types: []int{LogTypeConsume, LogTypeRefund, LogTypeError}, Start: result.Starts[0], End: result.AsOf, UserIDs: ids[:n]}
		if err := readAgentUsage(state, filter, column, collect); err != nil {
			common.SysError("agent dashboard query failed: " + err.Error())
			return nil, errLogReadUnavailable
		}
		ids = ids[n:]
	}
	result.Partial = result.Partial || state.Source() == "original"
	for _, row := range series {
		result.Series = append(result.Series, row)
	}
	sort.Slice(result.Series, func(i, j int) bool {
		a, b := result.Series[i], result.Series[j]
		if a.total == b.total {
			return a.Name < b.Name
		}
		return a.total > b.total
	})
	if len(result.Series) > agentSeriesLimit {
		other := &AgentUsageSeries{Other: true, Points: make([]AgentUsage, days)}
		for _, s := range result.Series[agentSeriesLimit:] {
			for i, p := range s.Points {
				other.Points[i].add(p)
			}
		}
		result.Series = append(result.Series[:agentSeriesLimit:agentSeriesLimit], other)
	}
	return result, nil
}

// Aggregate inside the log database; never transfer request bodies or raw logs to the dashboard.
// The compact task markers are written by RecordTaskBillingLog. Adjustments affect spend,
// but not request counts or response times. A video precharge counts as one request.
// A successful task with a partial refund may carry actual tokens in its refund log.
func agentUsageSelect(column string, start int64) string {
	request := fmt.Sprintf(`type = %d AND (other IS NULL OR (other NOT LIKE '%%"agent_task_settlement":true%%'
            AND (other NOT LIKE '%%"video_token_billing":%%' OR other LIKE '%%"billing_phase":"precharge"%%')))`, LogTypeConsume)
	return fmt.Sprintf(`created_at - ((created_at - %[1]d) %% 3600) AS stat_hour, COALESCE(%[2]s, '') AS stat_subject,
        SUM(CASE WHEN type = %[3]d THEN COALESCE(quota,0) WHEN type = %[4]d THEN -COALESCE(quota,0) ELSE 0 END),
        SUM(CASE WHEN %[5]s THEN 1 ELSE 0 END),
        SUM(CASE WHEN type <> %[6]d THEN COALESCE(prompt_tokens,0) ELSE 0 END) +
            SUM(CASE WHEN type <> %[6]d THEN COALESCE(completion_tokens,0) ELSE 0 END),
        SUM(CASE WHEN %[5]s THEN COALESCE(completion_tokens,0) ELSE 0 END),
        SUM(CASE WHEN %[5]s THEN COALESCE(use_time,0) ELSE 0 END),
        SUM(CASE WHEN type = %[6]d THEN 1 ELSE 0 END)`,
		start, column, LogTypeConsume, LogTypeRefund, request, LogTypeError)
}

func readAgentUsage(state *LogReadState, filter logFilter, column string, collect func(*sql.Rows) error) error {
	ctx := logReadContext(state)
	fromSQL := func(ctx context.Context, db *gorm.DB) error {
		tx, err := filter.sqlQuery(db.WithContext(ctx))
		if err != nil {
			return err
		}
		rows, err := tx.Select(agentUsageSelect(tx.Statement.Quote(column), filter.Start)).Group("stat_hour, stat_subject").Rows()
		if err != nil {
			return err
		}
		return collect(rows)
	}
	store := clickHouseLogs
	if store == nil {
		state.source = "sql"
		return fromSQL(ctx, LOG_DB)
	}
	where, args, err := filter.where()
	if err != nil {
		return err
	}
	return store.readLogs(ctx, func(ctx context.Context) error {
		query := "SELECT " + agentUsageSelect(quoteClickHouseIdentifier(column), filter.Start) + " FROM " + store.table() + " WHERE " + where + " GROUP BY stat_hour, stat_subject"
		rows, err := store.db.QueryContext(ctx, query, args...)
		if err != nil {
			return err
		}
		// Never retry an already consumed stream against another database.
		state.source = "clickhouse"
		return collect(rows)
	}, func(ctx context.Context) error { return fromSQL(ctx, store.fallback) })
}

type AgentOverviewCredits struct {
	Granted   int64 `json:"granted"`
	Allocated int64 `json:"allocated"`
	Reclaimed int64 `json:"reclaimed"`
}

func GetAgentOverviewCredits(ctx context.Context, agentID int) (AgentOverviewCredits, error) {
	var credits AgentOverviewCredits
	if agentID <= 0 {
		return credits, ErrAgentAccess
	}
	err := DB.WithContext(ctx).Model(&AgentQuotaTransfer{}).Where("agent_id = ?", agentID).
		Select(`COALESCE(SUM(CASE WHEN customer_id = 0 AND amount < 0 THEN -amount ELSE 0 END),0) AS granted,
        COALESCE(SUM(CASE WHEN customer_id > 0 AND amount > 0 THEN amount ELSE 0 END),0) AS allocated,
        COALESCE(SUM(CASE WHEN customer_id > 0 AND amount < 0 THEN -amount ELSE 0 END),0) AS reclaimed`).Scan(&credits).Error
	return credits, err
}
