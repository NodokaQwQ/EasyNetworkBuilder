package telegrambot

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var client = &http.Client{
	Timeout:       40 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

type apiError struct {
	method     string
	code       int
	retryAfter time.Duration
}

func (e *apiError) Error() string {
	if e.code == http.StatusConflict {
		return "Telegram getUpdates conflict: check for a webhook or another polling bot"
	}
	return fmt.Sprintf("Telegram %s failed (code %d)", e.method, e.code)
}

func (b *bot) call(ctx context.Context, method string, data url.Values, result any) error {
	endpoint := b.cfg.Endpoint + b.cfg.BotToken + "/" + method
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(data.Encode()))
	if err != nil {
		return fmt.Errorf("Telegram %s: invalid request", method)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := client.Do(req)
	if err != nil {
		// Transport errors include the bot token in the request URL.
		return fmt.Errorf("Telegram %s: connection failed", method)
	}
	defer resp.Body.Close()
	var envelope struct {
		OK         bool `json:"ok"`
		Code       int  `json:"error_code"`
		Parameters struct {
			RetryAfter int `json:"retry_after"`
		} `json:"parameters"`
		Result json.RawMessage `json:"result"`
	}
	err = json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&envelope)
	if err != nil || !envelope.OK || resp.StatusCode != http.StatusOK {
		if envelope.Code == 0 {
			envelope.Code = resp.StatusCode
		}
		return &apiError{method, envelope.Code, time.Duration(envelope.Parameters.RetryAfter) * time.Second}
	}
	if result != nil && json.Unmarshal(envelope.Result, result) != nil {
		return fmt.Errorf("Telegram %s: malformed result", method)
	}
	return nil
}

func (b *bot) launch(ctx context.Context, text string) error {
	// Telegram only delivers the launcher. The web app uses the normal ENB session.
	button := map[string]any{
		"text":    "打开 ENB 小程序",
		"web_app": map[string]string{"url": b.cfg.MiniAppOrigin + "/admin/nodemgt/inbounds?mini=telegram"},
	}
	markup, err := json.Marshal(map[string]any{"inline_keyboard": [][]any{{button}}})
	if err != nil {
		return err
	}
	return b.sendMessage(ctx, url.Values{"chat_id": {b.cfg.AdminUserID}, "text": {text}, "reply_markup": {string(markup)}})
}

func (b *bot) send(ctx context.Context, thread, text string) error {
	data := url.Values{"chat_id": {b.cfg.ChatID}, "text": {text}, "link_preview_options": {`{"is_disabled":true}`}}
	if thread != "" {
		data.Set("message_thread_id", thread)
	}
	return b.sendMessage(ctx, data)
}

func (b *bot) sendMessage(ctx context.Context, data url.Values) error {
	interval := time.Second
	if strings.HasPrefix(data.Get("chat_id"), "-") {
		interval = 3 * time.Second // Telegram groups allow 20 messages per minute.
	}
	for attempt := 0; ; attempt++ {
		if delay := time.Until(b.nextSend); delay > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(delay):
			}
		}
		b.nextSend = time.Now().Add(interval)
		err := b.call(ctx, "sendMessage", data, nil)
		if e, ok := err.(*apiError); ok && e.code == http.StatusTooManyRequests && attempt == 0 {
			b.nextSend = time.Now().Add(max(interval, e.retryAfter))
			continue
		}
		return err
	}
}
