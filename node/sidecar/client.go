// Package sidecar is the local boundary for optional ENB implementation helpers.
package sidecar

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
)

const maxMessageSize = 8 << 20

type Request struct {
	ID     string          `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params,omitempty"`
}

// AsyncMessage is a sidecar notification delivered while a request is in flight.
// Notifications normally have no ID, but some helpers attach an event ID to them.
type AsyncMessage struct {
	ID     string          `json:"id,omitempty"`
	Method string          `json:"method,omitempty"`
	Params json.RawMessage `json:"params,omitempty"`
	Error  string          `json:"error,omitempty"`
}

type Response struct {
	ID     string          `json:"id,omitempty"`
	Method string          `json:"method,omitempty"`
	Params json.RawMessage `json:"params,omitempty"`
	Error  string          `json:"error,omitempty"`
}

// AsyncHandler receives sidecar notifications that are not the response to the
// request made by CallWithHandler.
type AsyncHandler func(AsyncMessage)

func Enabled(path string) bool { return strings.TrimSpace(path) != "" }

func Call(ctx context.Context, path, id, method string, params any) (Response, error) {
	return CallWithHandler(ctx, path, id, method, params, nil)
}

// CallWithHandler sends one request and waits for the response with the same ID.
// Sidecar notifications received before that response are passed to handler.
func CallWithHandler(ctx context.Context, path, id, method string, params any, handler AsyncHandler) (Response, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return Response{}, errors.New("sidecar is not configured")
	}
	payload, err := json.Marshal(params)
	if err != nil {
		return Response{}, fmt.Errorf("marshal sidecar params: %w", err)
	}
	conn, err := (&net.Dialer{}).DialContext(ctx, "unix", path)
	if err != nil {
		return Response{}, fmt.Errorf("connect sidecar: %w", err)
	}
	defer conn.Close()
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	encoded, err := json.Marshal(Request{ID: id, Method: method, Params: payload})
	if err != nil {
		return Response{}, fmt.Errorf("marshal sidecar request: %w", err)
	}
	encoded = append(encoded, '\n')
	if _, err := conn.Write(encoded); err != nil {
		return Response{}, fmt.Errorf("write sidecar request: %w", err)
	}
	reader := bufio.NewReader(io.LimitReader(conn, maxMessageSize))
	for {
		line, err := reader.ReadBytes('\n')
		if err != nil {
			return Response{}, fmt.Errorf("read sidecar response: %w", err)
		}
		var message AsyncMessage
		if err := json.Unmarshal(line, &message); err != nil {
			return Response{}, fmt.Errorf("decode sidecar response: %w", err)
		}
		if message.ID != id && isAsyncMessage(message) {
			if handler != nil {
				handler(message)
			}
			continue
		}
		if message.ID != id {
			continue
		}
		response := Response{
			ID:     message.ID,
			Method: message.Method,
			Params: message.Params,
			Error:  message.Error,
		}
		if response.Error != "" {
			return response, errors.New(response.Error)
		}
		return response, nil
	}
}

func isAsyncMessage(message AsyncMessage) bool {
	if message.Method == "" {
		return false
	}
	return message.ID == "" || IsAsyncMethod(message.Method)
}

// IsAsyncMethod identifies helper notifications that may carry an event ID.
func IsAsyncMethod(method string) bool {
	switch method {
	case "nodemgt.usage", "nodemgt.presence", "core_status":
		return true
	default:
		return false
	}
}

func EnsureSocket(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSocket == 0 {
		return fmt.Errorf("sidecar path is not a Unix socket")
	}
	return nil
}
