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

type Response struct {
	ID     string          `json:"id,omitempty"`
	Method string          `json:"method,omitempty"`
	Params json.RawMessage `json:"params,omitempty"`
	Error  string          `json:"error,omitempty"`
}

func Enabled(path string) bool { return strings.TrimSpace(path) != "" }

func Call(ctx context.Context, path, id, method string, params any) (Response, error) {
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
		var response Response
		if err := json.Unmarshal(line, &response); err != nil {
			return Response{}, fmt.Errorf("decode sidecar response: %w", err)
		}
		// Reports such as nodemgt.usage/core_status are asynchronous and do not
		// belong to this request. A later event channel will forward them to Head.
		if response.ID != id {
			continue
		}
		if response.Error != "" {
			return response, errors.New(response.Error)
		}
		return response, nil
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
