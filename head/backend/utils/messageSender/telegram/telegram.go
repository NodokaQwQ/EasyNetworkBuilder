package telegram

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/utils/messageSender/factory"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/utils/messageSender/outboundhttp"
)

func APIEndpoint(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "https://api.telegram.org/bot", nil
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || strings.ContainsAny(raw, "?#") || u.Path == "" {
		return "", errors.New("invalid Telegram API endpoint; include the /bot path")
	}
	if u.Scheme != "https" && !(u.Scheme == "http" && net.ParseIP(u.Hostname()).IsLoopback()) {
		return "", errors.New("Telegram API endpoint requires HTTPS except on loopback")
	}
	return raw, nil
}

func NewAPIClient(timeout time.Duration) *http.Client {
	c := outboundhttp.NewClient(timeout)
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return c
}

var sendClient = NewAPIClient(30 * time.Second)

type TelegramSender struct {
	Addition
}

func (t *TelegramSender) GetName() string {
	return "telegram"
}

func (t *TelegramSender) GetConfiguration() factory.Configuration {
	return &t.Addition
}

func (t *TelegramSender) Init() error {
	// 初始化逻辑，如果需要的话
	return nil
}

func (t *TelegramSender) Destroy() error {
	// 清理逻辑，如果需要的话
	return nil
}

func (t *TelegramSender) SendTextMessage(message, title string) error {
	fullMessage := message
	if title != "" {
		fullMessage = fmt.Sprintf("<b>%s</b>\n%s", title, message)
	}

	if fullMessage == "" {
		return errors.New("message is empty")
	}

	base, err := APIEndpoint(t.Addition.Endpoint)
	if err != nil {
		return err
	}
	endpoint := base + t.Addition.BotToken + "/sendMessage"

	data := url.Values{}
	data.Set("chat_id", t.Addition.ChatID)
	data.Set("text", fullMessage)
	data.Set("parse_mode", "HTML")

	// Add message_thread_id if provided
	if t.Addition.MessageThreadID != "" {
		data.Set("message_thread_id", t.Addition.MessageThreadID)
	}

	resp, err := sendClient.PostForm(endpoint, data)
	if err != nil {
		return errors.New("Telegram sendMessage: connection failed")
	}
	defer resp.Body.Close()

	var result struct {
		Ok          bool   `json:"ok"`
		Description string `json:"description"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return fmt.Errorf("failed to decode response: %v", err)
	}

	if resp.StatusCode != http.StatusOK {
		if result.Description != "" {
			return fmt.Errorf("telegram API error: %s", result.Description)
		}
		return fmt.Errorf("telegram API returned non-OK status: %d", resp.StatusCode)
	}

	if !result.Ok {
		return fmt.Errorf("telegram API error: %s", result.Description)
	}

	return nil
}

func init() {
	factory.RegisterMessageSender(func() factory.IMessageSender {
		return &TelegramSender{}
	})
}

// 确保实现了 IMessageSender 接口
var _ factory.IMessageSender = (*TelegramSender)(nil)
