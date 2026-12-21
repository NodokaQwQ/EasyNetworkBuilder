package telegrambot

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/database/dbcore"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/database/metricstore"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/database/models"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/pkg/metric"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/pkg/timeutil"
	v2 "github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/protocol/v2"
	"gorm.io/gorm"
)

func detailPages(ctx context.Context, node models.Client, index int, online bool, r *v2.Report, now time.Time) []string {
	state := "离线"
	if online {
		state = "在线"
	}
	header := fmt.Sprintf("#%d  %s · %s · %s\n%s 北京时间", index+1, nodeName(node, index), regionName(node.Region), state, now.In(timeutil.BeijingLocation).Format("01-02 15:04:05"))
	if r == nil || r.UpdatedAt.IsZero() {
		header += "\n暂无上报"
	} else {
		header += "\n最近上报 " + r.UpdatedAt.In(timeutil.BeijingLocation).Format("01-02 15:04:05")
		if online && now.Sub(r.UpdatedAt) <= time.Minute {
			header += fmt.Sprintf("\nCPU %.0f%% · 内存 %s · 磁盘 %s\n↑ %s  ↓ %s · TCP %d / UDP %d", r.CPU.Usage, usage(r.Ram.Used, r.Ram.Total), usage(r.Disk.Used, r.Disk.Total), rate(r.Network.Up), rate(r.Network.Down), r.Connections.TCP, r.Connections.UDP)
		} else if online {
			header += "（等待新数据）"
		}
	}
	start := now.Add(-6 * time.Hour)
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	db := dbcore.GetDBInstance().WithContext(ctx)
	routes, err := routeLines(db, node.UUID, start, now)
	if err != nil {
		routes = []string{"回程监测暂时不可用"}
	}
	probes, err := probeLines(ctx, db, metricstore.GetStore(), node.UUID, start, now)
	if err != nil {
		probes = []string{"探测统计暂时不可用"}
	}
	lines := append([]string{"\n近 6 小时 · 延迟与丢包"}, probes...)
	if len(routes) > 0 {
		lines = append(lines, "\n近 6 小时 · 回程线路")
		lines = append(lines, routes...)
	}
	return paginate(header, lines, "\n")
}

func probeLines(ctx context.Context, db *gorm.DB, store *metric.Store, uuid string, start, end time.Time) ([]string, error) {
	var tasks []models.PingTask
	if err := db.Select("id", "name", "clients").Order("weight, id").Find(&tasks).Error; err != nil {
		return nil, err
	}
	assigned := tasks[:0]
	for _, task := range tasks {
		if task.AppliesToClient(uuid) {
			assigned = append(assigned, task)
		}
	}
	if len(assigned) == 0 {
		return []string{"未配置探测任务"}, nil
	}
	if store == nil {
		return nil, fmt.Errorf("metric store unavailable")
	}
	// Fetch all targets together; keep task tags to avoid mixing different destinations.
	interval := store.CompatibleSeriesIntervalForMetric(ctx, metricstore.MetricPingLatency, start, end, time.Minute)
	latencyQuery := metric.AggregateQuery{
		Query:       metric.Query{MetricName: metricstore.MetricPingLatency, EntityID: uuid, Start: start, End: end, Order: metric.OrderAsc},
		Aggregation: metric.AggAvg, Interval: interval, PreserveSeries: true,
	}
	lossQuery := latencyQuery
	lossQuery.MetricName = metricstore.MetricPingLoss
	series, err := store.SeriesBatch(ctx, []metric.AggregateQuery{latencyQuery, lossQuery}, end)
	if err != nil {
		return nil, err
	}
	group := func(points []metric.AggregatePoint) map[string][]metric.AggregatePoint {
		byTask := make(map[string][]metric.AggregatePoint)
		for _, point := range points {
			id := point.Tags["task_id"]
			byTask[id] = append(byTask[id], point)
		}
		return byTask
	}
	avg, loss := group(series[0]), group(series[1])
	lines := make([]string, 0, len(assigned))
	for _, task := range assigned {
		id := strconv.FormatUint(uint64(task.Id), 10)
		name := cleanLabel(task.Name, 64)
		if name == "" {
			name = "任务 #" + id
		}
		stats := metricstore.CombinePingHealthStats(metricstore.PingLossStatsFromPoints(loss[id]), avg[id], nil, nil, loss[id])
		if stats.Total == 0 {
			lines = append(lines, name+" · 暂无样本")
			continue
		}
		latency := "延迟未知"
		if stats.Successful == 0 {
			latency = "无成功探测"
		} else if stats.HasLatency {
			latency = fmt.Sprintf("平均 %.1f ms", stats.AverageLatencyMS)
		}
		lines = append(lines, fmt.Sprintf("%s · %s · 丢包 %.2f%%（%d/%d）", name, latency, stats.LossRate(), stats.Lost, stats.Total))
	}
	return lines, nil
}

func routeLines(db *gorm.DB, uuid string, start, end time.Time) ([]string, error) {
	var tasks []models.ReturnRouteTask
	if err := db.Select("id", "name", "expected_line", "enabled").Where("client = ?", uuid).Order("id").Find(&tasks).Error; err != nil {
		return nil, err
	}
	if len(tasks) == 0 {
		return nil, nil
	}
	ids := db.Model(&models.ReturnRouteTask{}).Select("id").Where("client = ?", uuid)
	var statuses []models.ReturnRouteStatus
	if err := db.Select("task_id", "current_line", "state", "last_error", "last_checked_at").Where("task_id IN (?)", ids).Find(&statuses).Error; err != nil {
		return nil, err
	}
	byID := make(map[uint]models.ReturnRouteStatus, len(statuses))
	for _, s := range statuses {
		byID[s.TaskId] = s
	}
	events := db.Model(&models.ReturnRouteEvent{}).Where("client = ? AND task_id IN (?) AND occurred_at BETWEEN ? AND ? AND kind IN ?", uuid, ids, start, end, []string{"switch", "recovery"}).Session(&gorm.Session{})
	var counts []struct {
		TaskID uint
		Kind   string
		Total  int64
	}
	if err := events.Select("task_id, kind, count(*) AS total").Group("task_id, kind").Scan(&counts).Error; err != nil {
		return nil, err
	}
	switches, recoveries := map[uint]int64{}, map[uint]int64{}
	for _, c := range counts {
		if c.Kind == "switch" {
			switches[c.TaskID] = c.Total
		} else {
			recoveries[c.TaskID] = c.Total
		}
	}
	var lines []string
	names := make(map[uint]string, len(tasks))
	for _, task := range tasks {
		name := cleanLabel(task.Name, 64)
		if name == "" {
			name = fmt.Sprintf("回程 #%d", task.Id)
		}
		names[task.Id] = name
		s := byID[task.Id]
		state := map[string]string{"healthy": "正常", "switched": "已切线", "observing": "确认中", "unknown": "未知"}[s.State]
		switch {
		case !task.Enabled:
			state = "已停用"
		case s.LastError != "":
			state = "探测异常"
		case state == "":
			state = "等待探测"
		}
		if task.Enabled && s.CurrentLine != "" {
			state += " · " + cleanLabel(s.CurrentLine, 32)
		}
		if task.Enabled && s.LastCheckedAt != nil && s.LastCheckedAt.Before(start) {
			state += "（近 6 小时未更新）"
		}
		lines = append(lines, fmt.Sprintf("%s · %s（预期 %s）\n切线 %d 次 · 恢复 %d 次", name, state, cleanLabel(task.ExpectedLine, 32), switches[task.Id], recoveries[task.Id]))
	}
	if len(counts) > 0 {
		var recent []models.ReturnRouteEvent
		if err := events.Select("task_id", "occurred_at", "kind", "from_line", "to_line").Order("occurred_at DESC, id DESC").Limit(5).Find(&recent).Error; err != nil {
			return nil, err
		}
		lines = append(lines, "\n最近线路变化")
		for _, e := range recent {
			kind := "切线"
			if e.Kind == "recovery" {
				kind = "恢复"
			}
			lines = append(lines, fmt.Sprintf("%s %s %s · %s → %s", e.OccurredAt.In(timeutil.BeijingLocation).Format("15:04:05"), names[e.TaskId], kind, cleanLabel(e.FromLine, 32), cleanLabel(e.ToLine, 32)))
		}
	}
	return lines, nil
}
