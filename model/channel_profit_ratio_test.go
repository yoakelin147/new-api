package model

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/require"
)

func TestProfitRatioUpgradeAndHistoricalReports(t *testing.T) {
	truncateTables(t)
	oldQuota := common.QuotaPerUnit
	common.QuotaPerUnit = 500000
	t.Cleanup(func() { common.QuotaPerUnit = oldQuota })
	legacy := []ChannelProfitRatio{
		{ChannelId: 42, Group: "vip", UpstreamRatio: .4, Enabled: true},
		{ChannelId: 42, ModelName: "text", Group: "vip", UpstreamRatio: .2, Enabled: true},
	}
	require.NoError(t, DB.Create(&legacy).Error)
	for _, r := range []ChannelProfitRatioInput{
		{ChannelId: 42, UpstreamRatio: .5, Enabled: true},
		{ChannelId: 42, ModelName: "text", UpstreamRatio: .3, Enabled: true},
	} {
		_, err := SaveChannelProfitRatio(r)
		require.NoError(t, err)
	}
	for _, group := range []string{"vip", "default"} {
		for _, name := range []string{"text", "image"} {
			require.NoError(t, DB.Create(&Log{UserId: 1, Username: "test", Group: group, ChannelId: 42,
				ModelName: name, CreatedAt: 100, Type: LogTypeConsume, Quota: 500000, Other: `{"group_ratio":1}`}).Error)
		}
	}
	query := ProfitStatisticsQuery{LogType: LogTypeConsume, StartTimestamp: 50, EndTimestamp: 200, ExportAll: true}
	read := func() map[string]float64 {
		rows, total, summary, err := GetProfitStatistics(query, 0, 10)
		require.NoError(t, err)
		require.Equal(t, 4, total)
		require.Equal(t, 0, summary.UnconfiguredRows)
		require.Equal(t, 4.0, summary.CustomerAmount)
		costs := map[string]float64{}
		for _, row := range rows {
			require.NotNil(t, row.UpstreamCost)
			costs[row.Group+"/"+row.ModelName] = *row.UpstreamCost
		}
		return costs
	}
	before := map[string]float64{"vip/text": .2, "vip/image": .4, "default/text": .3, "default/image": .5}
	require.Equal(t, before, read())
	require.NoError(t, DB.AutoMigrate(&ChannelProfitRatio{}))
	require.True(t, DB.Migrator().HasIndex(&ChannelProfitRatio{}, "idx_channel_profit_ratio_scope"))
	require.False(t, DB.Migrator().HasColumn(&ChannelProfitRatio{}, "revision"))
	require.Equal(t, before, read())
	for _, input := range []ChannelProfitRatioInput{
		{ChannelId: 42, Group: " arbitrary "},
		{Id: legacy[0].Id, ChannelId: 42},
		{Id: legacy[1].Id, ChannelId: 42, Group: "vip"},
	} {
		_, err := SaveChannelProfitRatio(input)
		require.Error(t, err)
	}
	require.Equal(t, before, read())
	list, err := ListChannelProfitRatios()
	require.NoError(t, err)
	require.Len(t, list, 4)
	for _, rule := range list {
		if rule.Group != "" {
			require.NoError(t, DeleteChannelProfitRatio(rule.Id, rule.Revision))
		}
	}
	require.Equal(t, map[string]float64{"vip/text": .3, "vip/image": .5, "default/text": .3, "default/image": .5}, read())
	query.Group = "vip"
	_, total, summary, err := GetProfitStatistics(query, 0, 10)
	require.NoError(t, err)
	require.Equal(t, 2, total)
	require.InDelta(t, .8, summary.UpstreamCost, 1e-9)
}

func TestProfitRatioMergeConflict(t *testing.T) {
	for _, keep := range []string{"current", "legacy"} {
		t.Run(keep, func(t *testing.T) {
			truncateTables(t)
			rules := []ChannelProfitRatio{
				{ChannelId: 11, ModelName: "a", Group: "vip", UpstreamRatio: 0, Remark: "old", Enabled: true},
				{ChannelId: 11, ModelName: "a", UpstreamRatio: .4, Remark: "new", Enabled: true},
				{ChannelId: 11, ModelName: "a", Group: "other", UpstreamRatio: .6, Enabled: true},
				{ChannelId: 11, UpstreamRatio: .8, Enabled: true},
				{ChannelId: 12, ModelName: "a", UpstreamRatio: .7, Enabled: true},
			}
			require.NoError(t, DB.Create(&rules).Error)
			source, target := rules[0], rules[1]
			require.NoError(t, DB.Model(&source).UpdateColumn("enabled", false).Error)
			source.Enabled = false
			input := ChannelProfitRatioMerge{Revision: source.revision(), TargetRevision: target.revision(), Keep: keep}
			require.NoError(t, MergeChannelProfitRatio(source.Id, input))
			require.Error(t, MergeChannelProfitRatio(source.Id, input))
			var actual []ChannelProfitRatio
			require.NoError(t, DB.Order("id").Find(&actual).Error)
			require.Len(t, actual, 4)
			if keep == "legacy" {
				target.Remark, target.UpstreamRatio, target.Enabled = "old", 0, false
				target.UpdatedAt = actual[0].UpdatedAt
			}
			require.Equal(t, append([]ChannelProfitRatio{target}, rules[2:]...), actual)
		})
	}
}

func TestProfitRatioMergeRejectsStaleConfirmation(t *testing.T) {
	truncateTables(t)
	source := ChannelProfitRatio{ChannelId: 11, Group: "vip", UpstreamRatio: .1, Enabled: true}
	require.NoError(t, DB.Create(&source).Error)
	request := ChannelProfitRatioMerge{Revision: source.revision(), Keep: "legacy"}
	current, err := SaveChannelProfitRatio(ChannelProfitRatioInput{ChannelId: 11, UpstreamRatio: .2, Enabled: true})
	require.NoError(t, err)
	require.ErrorIs(t, MergeChannelProfitRatio(source.Id, request), errRatioChanged)
	request.TargetRevision = current.Revision
	require.NoError(t, DB.Model(current).UpdateColumn("upstream_ratio", .3).Error)
	require.ErrorIs(t, MergeChannelProfitRatio(source.Id, request), errRatioChanged)
	require.ErrorIs(t, DeleteChannelProfitRatio(current.Id, request.TargetRevision), errRatioChanged)
	require.ErrorIs(t, DeleteChannelProfitRatio(source.Id, ""), errRatioChanged)
	list, err := ListChannelProfitRatios()
	require.NoError(t, err)
	require.Len(t, list, 2)
	require.Equal(t, .3, list[0].UpstreamRatio)
	require.Equal(t, .1, list[1].UpstreamRatio)
	require.NoError(t, DeleteChannelProfitRatio(current.Id, list[0].Revision))
	require.ErrorIs(t, MergeChannelProfitRatio(source.Id, request), errRatioChanged)
}
