// Package telegrambot runs the read-only Telegram commands independently of alert routes.
package telegrambot

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/database"
	logger "github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/utils/log"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/utils/messageSender/telegram"
	"gorm.io/gorm"
)

var (
	mu     sync.Mutex
	cancel context.CancelFunc
	done   chan struct{}
)

func ParseConfig(raw string) (telegram.Addition, error) {
	var cfg telegram.Addition
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return cfg, errors.New("invalid Telegram settings")
	}
	cfg.AdminUserID = strings.TrimSpace(cfg.AdminUserID)
	cfg.MiniAppOrigin = strings.TrimSpace(cfg.MiniAppOrigin)
	if cfg.MiniAppOrigin != "" {
		u, err := url.Parse(cfg.MiniAppOrigin)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil ||
			(u.EscapedPath() != "" && u.EscapedPath() != "/") || strings.ContainsAny(cfg.MiniAppOrigin, "?#") {
			return cfg, errors.New("Telegram Mini App requires an HTTPS origin such as https://head.example.org")
		}
		if cfg.AdminUserID == "" {
			return cfg, errors.New("Telegram Mini App requires an admin user ID")
		}
		cfg.MiniAppOrigin = "https://" + u.Host
	}
	if cfg.AdminUserID != "" {
		if id, err := strconv.ParseInt(cfg.AdminUserID, 10, 64); err != nil || id <= 0 || strconv.FormatInt(id, 10) != cfg.AdminUserID {
			return cfg, errors.New("Telegram admin user ID must be a positive integer")
		}
	}
	if !cfg.CommandsEnabled {
		return cfg, nil
	}
	cfg.ChatID = strings.TrimSpace(cfg.ChatID)
	cfg.MessageThreadID = strings.TrimSpace(cfg.MessageThreadID)
	cfg.BotToken = strings.TrimSpace(cfg.BotToken)
	cfg.Endpoint = strings.TrimSpace(cfg.Endpoint)
	if cfg.BotToken == "" {
		return cfg, errors.New("Telegram commands require a bot token")
	}
	if cfg.Endpoint == "" {
		cfg.Endpoint = "https://api.telegram.org/bot"
	}
	u, err := url.Parse(cfg.Endpoint)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || u.RawQuery != "" || u.Fragment != "" {
		return cfg, errors.New("invalid Telegram API endpoint")
	}
	if id, err := strconv.ParseInt(cfg.ChatID, 10, 64); err != nil || id == 0 || strconv.FormatInt(id, 10) != cfg.ChatID {
		return cfg, errors.New("Telegram commands require a numeric chat ID")
	}
	if cfg.MessageThreadID != "" {
		if id, err := strconv.ParseInt(cfg.MessageThreadID, 10, 64); err != nil || id <= 0 || strconv.FormatInt(id, 10) != cfg.MessageThreadID {
			return cfg, errors.New("Telegram topic ID must be a positive integer")
		}
	}
	return cfg, nil
}

// Reload serializes config reads and waits for the previous getUpdates to stop.
func Reload() error {
	mu.Lock()
	defer mu.Unlock()
	stopLocked()
	row, err := database.GetMessageSenderConfigByName("telegram")
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	cfg, err := ParseConfig(row.Addition)
	if err != nil || !cfg.CommandsEnabled {
		return err
	}
	ctx, stop := context.WithCancel(context.Background())
	cancel, done = stop, make(chan struct{})
	b := &bot{cfg: cfg, started: time.Now().Unix()}
	go func() {
		defer close(done)
		b.run(ctx)
	}()
	return nil
}

func Stop() {
	mu.Lock()
	defer mu.Unlock()
	stopLocked()
}

func stopLocked() {
	if cancel != nil {
		cancel()
		<-done
		cancel = nil
	}
}

type bot struct {
	cfg      telegram.Addition
	username string
	started  int64
	offset   int64
	nextSend time.Time
}

type sender struct {
	ID    int64 `json:"id"`
	IsBot bool  `json:"is_bot"`
}

type message struct {
	Chat struct {
		ID   int64  `json:"id"`
		Type string `json:"type"`
	} `json:"chat"`
	From   sender `json:"from"`
	Thread int64  `json:"message_thread_id"`
	Topic  bool   `json:"is_topic_message"`
	Text   string `json:"text"`
	Date   int64  `json:"date"`
}

type update struct {
	ID      int64   `json:"update_id"`
	Message message `json:"message"`
}

func (b *bot) canLaunch(m message) bool {
	return b.cfg.MiniAppOrigin != "" && m.Chat.Type == "private" && !m.From.IsBot &&
		m.From.ID > 0 && m.From.ID == m.Chat.ID && strconv.FormatInt(m.From.ID, 10) == b.cfg.AdminUserID
}

func (b *bot) canQuery(m message) bool {
	return strconv.FormatInt(m.Chat.ID, 10) == b.cfg.ChatID &&
		(b.cfg.MessageThreadID == "" || strconv.FormatInt(m.Thread, 10) == b.cfg.MessageThreadID)
}

func (b *bot) command(u update) (string, string) {
	m := u.Message
	if m.From.IsBot || m.Date < b.started || m.Date < time.Now().Add(-2*time.Minute).Unix() {
		return "", ""
	}
	fields := strings.Fields(m.Text)
	if len(fields) == 0 {
		return "", ""
	}
	cmd, target, addressed := strings.Cut(fields[0], "@")
	if addressed && !strings.EqualFold(target, b.username) {
		return "", ""
	}
	if b.canLaunch(m) && (cmd == "/manage" || cmd == "/start" || cmd == "/help") {
		return cmd, ""
	}
	if !b.canQuery(m) {
		return "", ""
	}
	switch cmd {
	case "/status":
		return cmd, strings.Join(fields[1:], " ")
	case "/list", "/offline", "/help", "/start":
		return cmd, ""
	}
	return "", ""
}

func (b *bot) run(ctx context.Context) {
	backoff := time.Second
	for ctx.Err() == nil {
		err := b.poll(ctx)
		if err == nil {
			backoff = time.Second
			continue
		}
		if ctx.Err() != nil {
			return
		}
		logger.Warnf("telegram-bot", "%v", err)
		var apiErr *apiError
		if errors.As(err, &apiErr) {
			backoff = max(backoff, apiErr.retryAfter)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		backoff = min(2*backoff, time.Minute)
	}
}

func (b *bot) poll(ctx context.Context) error {
	if b.username == "" {
		var me struct {
			Username string `json:"username"`
		}
		if err := b.call(ctx, "getMe", nil, &me); err != nil {
			return err
		}
		if me.Username == "" {
			return errors.New("Telegram getMe returned no username")
		}
		b.username = me.Username
	}
	var updates []update
	params := url.Values{"offset": {strconv.FormatInt(b.offset, 10)}, "timeout": {"25"}, "allowed_updates": {`["message"]`}}
	if err := b.call(ctx, "getUpdates", params, &updates); err != nil {
		return err
	}
	for _, u := range updates {
		if u.ID < b.offset {
			continue
		}
		b.offset = u.ID + 1
		cmd, arg := b.command(u)
		if cmd == "" {
			continue
		}
		if b.canLaunch(u.Message) && (cmd == "/manage" || cmd == "/start" || cmd == "/help") {
			text := "ENB · 节点管理"
			if cmd != "/manage" && b.canQuery(u.Message) {
				text = helpText
			}
			if err := b.launch(ctx, text); err != nil {
				return err
			}
			continue
		}
		thread := b.cfg.MessageThreadID
		if u.Message.Topic && u.Message.Thread > 0 {
			thread = strconv.FormatInt(u.Message.Thread, 10)
		}
		for _, text := range reply(ctx, cmd, arg) {
			if err := b.send(ctx, thread, text); err != nil {
				return err
			}
		}
	}
	return nil
}
