package telegrambot

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/database/models"
	v2 "github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/protocol/v2"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/utils/messageSender/telegram"
)

func TestCommandsOptIn(t *testing.T) {
	cfg, err := ParseConfig(`{"chat_id":"@channel"}`)
	if err != nil || cfg.CommandsEnabled {
		t.Fatal("legacy notification-only setting rejected or enabled commands")
	}
	for _, bad := range []string{
		`{"endpoint":"https://[invalid/bot"}`,
		`{"endpoint":"http://api.telegram.org/bot"}`,
		`{"endpoint":"https://user@example.org/bot"}`,
		`{"commands_enabled":true,"chat_id":"@channel","bot_token":"test"}`,
		`{"commands_enabled":true,"chat_id":"1","message_thread_id":"-2","bot_token":"test"}`,
		`{"commands_enabled":true,"chat_id":"1"}`,
		`{"mini_app_origin":"https://head.example.org"}`,
		`{"admin_user_id":"-100","mini_app_origin":"https://head.example.org"}`,
		`{"admin_user_id":"42","mini_app_origin":"http://head.example.org"}`,
		`{"admin_user_id":"42","mini_app_origin":"https://user@head.example.org"}`,
		`{"admin_user_id":"42","mini_app_origin":"https://head.example.org/admin"}`,
		`{"admin_user_id":"42","mini_app_origin":"https://head.example.org?temp_key=test"}`,
	} {
		if _, err := ParseConfig(bad); err == nil {
			t.Errorf("expected invalid command settings: %s", bad)
		}
	}
}

func TestPrivateMiniAppLaunch(t *testing.T) {
	cfg, err := ParseConfig(`{"commands_enabled":true,"chat_id":"-100","message_thread_id":"5","admin_user_id":"42","mini_app_origin":"https://head.example.org/","bot_token":"test"}`)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().Unix()
	sent := make(chan string, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/bottest/getUpdates":
			if r.FormValue("allowed_updates") != `["message"]` {
				t.Error("unexpected callback subscription")
			}
			fmt.Fprintf(w, `{"ok":true,"result":[
			{"update_id":1,"message":{"date":%[1]d,"chat":{"type":"supergroup","id":-100},"message_thread_id":5,"from":{"id":42},"text":"/manage"}},
			{"update_id":2,"message":{"date":%[1]d,"chat":{"type":"private","id":41},"from":{"id":41},"text":"/manage"}},
			{"update_id":3,"message":{"date":%[1]d,"chat":{"type":"private","id":42},"from":{"id":41},"text":"/manage"}},
			{"update_id":4,"callback_query":{"from":{"id":42},"data":"old"}},
			{"update_id":5,"message":{"date":%[1]d,"chat":{"type":"private","id":42},"from":{"id":42},"text":"/manage@ENBbot"}}]}`, now)
		case "/bottest/sendMessage":
			if r.FormValue("chat_id") != "42" || r.FormValue("message_thread_id") != "" {
				t.Error("not a private reply")
			}
			sent <- r.FormValue("reply_markup")
			fmt.Fprint(w, `{"ok":true,"result":{}}`)
		default:
			t.Errorf("unexpected request: %s", r.URL.Path)
		}
	}))
	defer srv.Close()
	cfg.Endpoint = srv.URL + "/bot"
	b := bot{cfg: cfg, username: "ENBbot", started: now}
	if err := b.poll(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(sent) != 1 {
		t.Fatalf("got %d replies", len(sent))
	}
	var markup struct {
		Rows [][]struct {
			WebApp struct {
				URL string `json:"url"`
			} `json:"web_app"`
		} `json:"inline_keyboard"`
	}
	if err := json.Unmarshal([]byte(<-sent), &markup); err != nil || len(markup.Rows) != 1 || len(markup.Rows[0]) != 1 || markup.Rows[0][0].WebApp.URL != "https://head.example.org/admin/nodemgt/inbounds?mini=telegram" {
		t.Fatalf("bad launcher: %+v, %v", markup, err)
	}
	var u update
	u.Message.Chat.ID, u.Message.Chat.Type, u.Message.From.ID, u.Message.Date = 42, "private", 42, now
	u.Message.Text = "/status"
	if cmd, _ := b.command(u); cmd != "" {
		t.Error("launcher permission must not expand query scope")
	}
	u.Message.Text = "/manage"
	b.cfg.MiniAppOrigin = ""
	if cmd, _ := b.command(u); cmd != "" {
		t.Error("legacy admin ID alone must not enable management")
	}
}

func TestPollScopeAndCancellation(t *testing.T) {
	now := time.Now().Unix()
	ack := make(chan struct{}, 1)
	sent := make(chan string, 5)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/botT/getMe":
			fmt.Fprint(w, `{"ok":true,"result":{"username":"ENBbot"}}`)
		case "/botT/getUpdates":
			switch offset := r.FormValue("offset"); offset {
			case "0":
				fmt.Fprintf(w, `{"ok":true,"result":[
				{"update_id":1,"message":{"date":%[1]d,"chat":{"id":77},"message_thread_id":5,"text":"/help"}},
				{"update_id":2,"message":{"date":%[1]d,"chat":{"id":-100},"message_thread_id":7,"text":"/help"}},
				{"update_id":3,"message":{"date":%[1]d,"chat":{"id":-100},"message_thread_id":5,"text":"/help@otherbot"}},
				{"update_id":4,"message":{"date":1,"chat":{"id":-100},"message_thread_id":5,"text":"/help"}},
				{"update_id":5,"message":{"date":%[1]d,"chat":{"id":-100},"message_thread_id":5,"text":"/help@enbbot"}},
				{"update_id":6,"message":{"date":%[1]d,"chat":{"id":-100},"message_thread_id":5,"text":"/help","from":{"is_bot":true}}}]}`, now)
			case "7":
				ack <- struct{}{}
				<-r.Context().Done()
			default:
				t.Errorf("unexpected offset %q", offset)
			}
		case "/botT/sendMessage":
			if r.FormValue("chat_id") != "-100" || r.FormValue("message_thread_id") != "5" || r.FormValue("parse_mode") != "" {
				t.Errorf("incorrect routing or formatting: %v", r.Form)
			}
			sent <- r.FormValue("text")
			fmt.Fprint(w, `{"ok":true,"result":{}}`)
		default:
			t.Errorf("unexpected method %s", r.URL.Path)
		}
	}))
	defer srv.Close()
	ctx, stop := context.WithTimeout(t.Context(), 2*time.Second)
	defer stop()
	b := bot{cfg: telegram.Addition{Endpoint: srv.URL + "/bot", BotToken: "T", ChatID: "-100", MessageThreadID: "5"}, started: now}
	exited := make(chan struct{})
	go func() { defer close(exited); b.run(ctx) }()
	select {
	case <-ack:
		stop()
	case <-ctx.Done():
		t.Fatal("updates not acknowledged")
	}
	select {
	case <-exited:
	case <-time.After(time.Second):
		t.Fatal("poll did not stop")
	}
	if len(sent) != 1 || !strings.Contains(<-sent, "/status") {
		t.Fatal("expected exactly one authorized help reply")
	}
}

func TestNetworkSnapshot(t *testing.T) {
	now := time.Now()
	nodes := []models.Client{{UUID: "a", Name: "Shanghai", Token: "secret"}, {UUID: "b", Name: "Tokyo"}, {UUID: "c", Name: "Singapore"}, {UUID: "d", Name: "Osaka"}}
	online := map[string]bool{"a": true, "b": true, "d": true}
	reports := map[string]*v2.Report{
		"a": {UpdatedAt: now, Network: v2.NetworkReport{Up: 1024, Down: 2048}, Ram: v2.RamReport{Used: 1, Total: 4}},
		"b": {UpdatedAt: now.Add(-2 * time.Minute), Network: v2.NetworkReport{Up: 8192}},
		"c": {UpdatedAt: now, Network: v2.NetworkReport{Down: 8192}},
	}
	full := strings.Join(statusPages(nodes, online, reports, now, false), "")
	for _, want := range []string{"在线 3/4 · 离线 1", "合计 ↑ 1.0 KiB/s  ↓ 2.0 KiB/s（1 台）", "内存 25%", "Tokyo  等待新数据", "Osaka  等待新数据", "离线 · Singapore"} {
		if !strings.Contains(full, want) {
			t.Errorf("missing %q in %s", want, full)
		}
	}
	if strings.Contains(full, "secret") {
		t.Error("token in status")
	}
	offline := strings.Join(statusPages(nodes, online, reports, now, true), "")
	if strings.Contains(offline, "Shanghai") || strings.Contains(offline, "Tokyo") || !strings.Contains(offline, "Singapore  最近上报") {
		t.Error(offline)
	}
}

func TestLongStatusPreservesNodes(t *testing.T) {
	nodes := make([]models.Client, 150)
	for i := range nodes {
		nodes[i].Name = fmt.Sprintf("node-%03d %s", i, strings.Repeat("港", 100))
	}
	pages := statusPages(nodes, nil, nil, time.Now(), false)
	for _, page := range pages {
		if len(page) > 4096 {
			t.Fatal("oversized message")
		}
	}
	all := strings.Join(pages, "")
	for i := range nodes {
		if strings.Count(all, fmt.Sprintf("node-%03d", i)) != 1 {
			t.Fatalf("missing or duplicated node %d", i)
		}
	}
}
