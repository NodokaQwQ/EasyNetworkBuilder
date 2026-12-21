package telegrambot

import (
	"strings"
	"testing"
	"time"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/database/metricstore"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/database/models"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/pkg/metric"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/utils/messageSender/telegram"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestListAndStatusSelection(t *testing.T) {
	b := bot{cfg: telegram.Addition{ChatID: "-99", MessageThreadID: "8"}, username: "ENBbot"}
	var u update
	u.Message.Chat.ID, u.Message.Thread, u.Message.Date = -99, 8, time.Now().Unix()
	u.Message.Text = "/status@enbbot  Tokyo   East"
	cmd, arg := b.command(u)
	require.Equal(t, "/status", cmd)
	require.Equal(t, "Tokyo East", arg)
	u.Message.Text = "/list"
	cmd, _ = b.command(u)
	require.Equal(t, "/list", cmd)
	u.Message.Thread = 9
	cmd, _ = b.command(u)
	require.Empty(t, cmd)
	nodes := []models.Client{{Name: "123"}, {UUID: "east", Name: "Tokyo East", Region: "JP", Token: "private-token"}, {Name: "Tokyo West"}, {Name: "Tokyo West"}, {}}
	require.Equal(t, []int{1}, findNodes(nodes, arg))
	for _, input := range []string{"2", "#2", "EAST", "tokyo east"} {
		require.Equal(t, []int{1}, findNodes(nodes, input))
	}
	require.Equal(t, []int{0}, findNodes(nodes, "=123"))
	require.Empty(t, findNodes(nodes, "0"))
	require.Empty(t, findNodes(nodes, "6"))
	all := strings.Join(listPages(nodes, map[string]bool{"east": true}, nil), "\n")
	require.Contains(t, all, "#2  Tokyo East · JP 日本 · 在线")
	require.Contains(t, all, "未命名节点 #5")
	require.NotContains(t, all, "private-token")
	matches := findNodes(nodes, "Tokyo West")
	require.Equal(t, []int{2, 3}, matches)
	listing := strings.Join(listPages(nodes, nil, matches), "\n")
	require.Contains(t, listing, "#3  Tokyo West")
	require.Contains(t, listing, "#4  Tokyo West")
	require.NotContains(t, listing, "Tokyo East")
}

func historyDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{DisableForeignKeyConstraintWhenMigrating: true})
	require.NoError(t, err)
	conn, err := db.DB()
	require.NoError(t, err)
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { conn.Close() })
	require.NoError(t, db.AutoMigrate(&models.PingTask{}, &models.ReturnRouteTask{}, &models.ReturnRouteStatus{}, &models.ReturnRouteEvent{}))
	return db
}

func TestProbeLinesUseSuccessfulSamplesAndCurrentAssignments(t *testing.T) {
	db := historyDB(t)
	ctx := t.Context()
	now := time.Now().UTC().Truncate(time.Minute)
	start := now.Add(-6 * time.Hour)
	store, err := metric.Open(ctx, metric.SQLite(":memory:", metric.WithMaxOpenConns(1)))
	require.NoError(t, err)
	defer store.Close()
	require.NoError(t, store.UpsertMetric(ctx, metric.Definition{Name: metricstore.MetricPingLatency, Type: metric.TypeGauge, RetentionDays: 30}))
	require.NoError(t, db.Create(&[]models.PingTask{
		{Id: 1, Name: "A", Clients: models.StringArray{"node"}},
		{Id: 2, Name: "B", Clients: models.StringArray{"node"}},
		{Id: 3, Name: "C", Clients: models.StringArray{"node"}},
		{Id: 4, Name: "other", Clients: models.StringArray{"other"}},
	}).Error)
	point := func(id, client string, ago time.Duration, value float64) metric.Point {
		return metric.Point{MetricName: metricstore.MetricPingLatency, EntityID: client, Timestamp: now.Add(-ago), Value: value, Tags: map[string]string{"task_id": id}}
	}
	require.NoError(t, store.WriteBatch(ctx, []metric.Point{
		point("1", "node", time.Minute, 120), point("1", "node", 2*time.Minute, 60), point("1", "node", 115*time.Second, -1), point("1", "node", 110*time.Second, 30),
		point("1", "node", 7*time.Hour, 990), point("1", "other", time.Minute, 888), point("2", "node", time.Minute, -1), point("4", "node", time.Minute, 100),
	}))
	lines, err := probeLines(ctx, db, store, "node", start, now)
	require.NoError(t, err)
	require.Equal(t, []string{"A · 平均 70.0 ms · 丢包 25.00%（1/4）", "B · 无成功探测 · 丢包 100.00%（1/1）", "C · 暂无样本"}, lines)
}

func TestRouteLinesFilterWindowNodeAndKind(t *testing.T) {
	db := historyDB(t)
	now := time.Now().UTC()
	start := now.Add(-6 * time.Hour)
	require.NoError(t, db.Create(&models.ReturnRouteTask{Id: 1, Name: "线路 A", Client: "node", ExpectedLine: "CN2", Enabled: true}).Error)
	require.NoError(t, db.Create(&models.ReturnRouteStatus{TaskId: 1, CurrentLine: "CN2", State: "healthy", LastCheckedAt: &now}).Error)
	for _, e := range []models.ReturnRouteEvent{
		{TaskId: 1, Client: "node", Kind: "switch", FromLine: "CN2", ToLine: "163", OccurredAt: now.Add(-2 * time.Hour)},
		{TaskId: 1, Client: "node", Kind: "recovery", FromLine: "163", ToLine: "CN2", OccurredAt: now.Add(-time.Hour)},
		{TaskId: 1, Client: "node", Kind: "switch", ToLine: "old", OccurredAt: start.Add(-time.Second)},
		{TaskId: 1, Client: "node", Kind: "blocked", ToLine: "excluded", OccurredAt: now},
		{TaskId: 1, Client: "other", Kind: "switch", ToLine: "excluded", OccurredAt: now},
	} {
		require.NoError(t, db.Create(&e).Error)
	}
	lines, err := routeLines(db, "node", start, now)
	require.NoError(t, err)
	require.Len(t, lines, 4)
	require.Contains(t, lines[0], "切线 1 次 · 恢复 1 次")
	require.Contains(t, lines[2], "恢复 · 163 → CN2")
	require.Contains(t, lines[3], "切线 · CN2 → 163")
	lines, err = routeLines(db, "unconfigured", start, now)
	require.NoError(t, err)
	require.Empty(t, lines)
}
