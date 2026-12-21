package telegrambot

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/database/clients"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/database/models"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/pkg/timeutil"
	v2 "github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/protocol/v2"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/web/agent"
	"golang.org/x/text/language"
	"golang.org/x/text/language/display"
)

const helpText = `ENB 网络查询
/list  服务器序号、名称、地区和在线状态
/status  全网状态、速率和资源使用率
/status 3 或 /status 香港  单机状态及近 6 小时延迟、丢包、回程切线
/offline  离线节点与最近上报时间
/help  查看命令`

func reply(ctx context.Context, cmd, arg string) []string {
	if cmd == "/help" || cmd == "/start" {
		return []string{helpText}
	}
	nodes, err := clients.GetAllClientBasicInfo()
	if err != nil {
		return []string{"ENB 暂时无法读取节点列表，请稍后重试。"}
	}
	online := make(map[string]bool)
	for _, id := range agent.GetAllOnlineUUIDs() {
		online[id] = true
	}
	if cmd == "/list" {
		return listPages(nodes, online, nil)
	}
	if cmd == "/status" && arg != "" {
		matches := findNodes(nodes, arg)
		if len(matches) == 0 {
			return []string{"未找到服务器。请用 /list 查看当前序号和名称。"}
		}
		if len(matches) > 1 {
			return listPages(nodes, online, matches)
		}
		i := matches[0]
		n := nodes[i]
		return detailPages(ctx, n, i, online[n.UUID], agent.GetLatestReport()[n.UUID], time.Now().UTC())
	}
	return statusPages(nodes, online, agent.GetLatestReport(), time.Now(), cmd == "/offline")
}

func cleanLabel(raw string, limit int) string {
	s := strings.Join(strings.Fields(raw), " ")
	if runes := []rune(s); len(runes) > limit {
		return string(runes[:limit-1]) + "…"
	}
	return s
}

func nodeName(node models.Client, i int) string {
	if name := cleanLabel(node.Name, 100); name != "" {
		return name
	}
	return fmt.Sprintf("未命名节点 #%d", i+1)
}

func regionName(raw string) string {
	label := cleanLabel(raw, 64)
	if label == "" {
		return "地区未知"
	}
	code := []rune(label)
	if len(code) != 2 {
		return label
	}
	for i, c := range code {
		if c >= 0x1F1E6 && c <= 0x1F1FF {
			code[i] = 'A' + c - 0x1F1E6
		}
	}
	region, err := language.ParseRegion(string(code))
	if err != nil {
		return label
	}
	return label + " " + display.Regions(language.SimplifiedChinese).Name(region)
}

// Return indices into the original server list, even for ambiguous names.
func findNodes(nodes []models.Client, arg string) []int {
	name, exactOnly := strings.CutPrefix(arg, "=")
	if !exactOnly {
		if n, err := strconv.Atoi(strings.TrimPrefix(arg, "#")); err == nil {
			if n > 0 && n <= len(nodes) {
				return []int{n - 1}
			}
			return nil
		}
	}
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" {
		return nil
	}
	var exact, partial []int
	for i, node := range nodes {
		candidate := strings.ToLower(nodeName(node, i))
		if candidate == name {
			exact = append(exact, i)
		} else if !exactOnly && strings.Contains(candidate, name) {
			partial = append(partial, i)
		}
	}
	if len(exact) > 0 {
		return exact
	}
	return partial
}

func listPages(nodes []models.Client, online map[string]bool, matches []int) []string {
	if len(nodes) == 0 {
		return []string{"ENB · 暂无服务器"}
	}
	header := fmt.Sprintf("ENB · 服务器列表（%d 台）\n用 /status 序号或名称查看详情", len(nodes))
	if matches == nil {
		matches = make([]int, len(nodes))
		for i := range nodes {
			matches[i] = i
		}
	} else {
		header = "匹配到多台服务器，请用 /status 序号查询"
	}
	lines := make([]string, 0, len(matches))
	for _, i := range matches {
		n := nodes[i]
		state := "离线"
		if online[n.UUID] {
			state = "在线"
		}
		lines = append(lines, fmt.Sprintf("#%d  %s · %s · %s", i+1, nodeName(n, i), regionName(n.Region), state))
	}
	return paginate(header, lines, "\n")
}

func statusPages(nodes []models.Client, online map[string]bool, reports map[string]*v2.Report, now time.Time, offlineOnly bool) []string {
	var lines []string
	var live, fresh int
	var up, down int64
	for i, node := range nodes {
		name := nodeName(node, i)
		r := reports[node.UUID]
		last := "暂无上报"
		if r != nil && !r.UpdatedAt.IsZero() {
			last = "最近上报 " + r.UpdatedAt.In(timeutil.BeijingLocation).Format("01-02 15:04:05")
		}
		if !online[node.UUID] {
			lines = append(lines, "离线 · "+name+"  "+last)
			continue
		}
		live++
		if offlineOnly {
			continue
		}
		if r == nil || now.Sub(r.UpdatedAt) > time.Minute {
			lines = append(lines, "在线 · "+name+"  等待新数据（"+last+"）")
			continue
		}
		fresh++
		up += max(0, r.Network.Up)
		down += max(0, r.Network.Down)
		lines = append(lines, fmt.Sprintf("在线 · %s\nCPU %.0f%% · 内存 %s · 磁盘 %s\n↑ %s  ↓ %s", name,
			r.CPU.Usage, usage(r.Ram.Used, r.Ram.Total), usage(r.Disk.Used, r.Disk.Total), rate(r.Network.Up), rate(r.Network.Down)))
	}
	title := "全网状态"
	if offlineOnly {
		title = "离线节点"
	}
	header := fmt.Sprintf("ENB %s · %s 北京时间\n在线 %d/%d · 离线 %d", title, now.In(timeutil.BeijingLocation).Format("01-02 15:04:05"), live, len(nodes), len(nodes)-live)
	if len(nodes) == 0 {
		return []string{header + "\n暂无节点"}
	}
	if offlineOnly && len(lines) == 0 {
		return []string{header + "\n全部节点在线"}
	}
	if fresh > 0 {
		header += fmt.Sprintf("\n合计 ↑ %s  ↓ %s（%d 台）", rate(up), rate(down), fresh)
	}
	return paginate(header, lines, "\n\n")
}

// A byte limit is conservative for Telegram's 4096-character limit.
func paginate(header string, lines []string, sep string) []string {
	pages := []string{header}
	for _, line := range lines {
		i := len(pages) - 1
		if len(pages[i])+len(line)+len(sep) > 4096 {
			pages = append(pages, header+sep+line)
		} else {
			pages[i] += sep + line
		}
	}
	return pages
}

func usage(used, total int64) string {
	if total <= 0 {
		return "未知"
	}
	return fmt.Sprintf("%.0f%%", 100*float64(used)/float64(total))
}

func rate(n int64) string {
	value := float64(max(0, n))
	for _, unit := range []string{"B", "KiB", "MiB", "GiB", "TiB"} {
		if value < 1024 || unit == "TiB" {
			return fmt.Sprintf("%.1f %s/s", value, unit)
		}
		value /= 1024
	}
	return "未知"
}
