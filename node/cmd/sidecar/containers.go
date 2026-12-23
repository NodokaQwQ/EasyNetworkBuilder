package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	pkg_flags "github.com/NodokaQwQ/EasyNetworkBuilder/node/cmd/flags"
	"github.com/NodokaQwQ/EasyNetworkBuilder/node/containers"
	v2 "github.com/NodokaQwQ/EasyNetworkBuilder/node/protocol/v2"
)

const (
	containerResultLimit = 1 << 20
	containerDeadlineMax = 4 * time.Minute
	containerJournalDir  = "/app/nodemgt/container-requests"
)

var sidecarContainerRequestID = regexp.MustCompile(`^[a-f0-9-]{36}$`)

type sidecarContainersHandler struct {
	mu      sync.Mutex
	active  map[string]context.CancelFunc
	journal string
	now     func() time.Time
	allowed func() bool
	execute func(context.Context, string, json.RawMessage) (json.RawMessage, error)
}

func newSidecarContainersHandler() *sidecarContainersHandler {
	loadSidecarContainerEnv()
	return &sidecarContainersHandler{
		active:  make(map[string]context.CancelFunc),
		journal: containerJournalDir,
		now:     time.Now,
		allowed: func() bool { return pkg_flags.PermissionAllowed("containers") },
		execute: func(ctx context.Context, action string, payload json.RawMessage) (json.RawMessage, error) {
			manager := containers.New()
			manager.SelfToken = pkg_flags.GlobalConfig.Token
			return manager.Execute(ctx, action, payload)
		},
	}
}

func loadSidecarContainerEnv() {
	if pkg_flags.GlobalConfig == nil {
		pkg_flags.GlobalConfig = &pkg_flags.Config{}
	}
	if value := strings.TrimSpace(os.Getenv("AGENT_TOKEN")); value != "" {
		pkg_flags.GlobalConfig.Token = value
	}
	if value := strings.TrimSpace(os.Getenv("AGENT_REMOTE_CONTROL_ENABLED")); value != "" {
		if enabled, err := strconv.ParseBool(value); err == nil {
			pkg_flags.GlobalConfig.RemoteControlEnabled = enabled
		}
	}
	if value := strings.TrimSpace(os.Getenv("AGENT_REMOTE_PERMISSIONS")); value != "" {
		pkg_flags.GlobalConfig.RemotePermissions = value
	}
}

// handle accepts the same typed host-container events as the old Node server.
// Invalid events are acknowledged by the transport but intentionally produce no
// result, matching processContainersEvent in node/server/containers.go.
func (h *sidecarContainersHandler) handle(method string, params json.RawMessage, report func(v2.ContainersResult)) bool {
	var q v2.ContainersRequest
	if v2.BindParams(params, &q) != nil || !sidecarContainerRequestID.MatchString(q.RequestID) {
		return true
	}
	if method == v2.MethodAgentContainersCancel {
		h.mu.Lock()
		cancel := h.active[q.RequestID]
		h.mu.Unlock()
		if cancel != nil {
			cancel()
		}
		return true
	}
	if method != v2.MethodAgentContainers {
		return false
	}

	h.mu.Lock()
	if _, exists := h.active[q.RequestID]; exists {
		h.mu.Unlock()
		return true
	}
	if len(h.active) > 0 {
		h.mu.Unlock()
		go report(v2.ContainersResult{RequestID: q.RequestID, Error: "another host container operation is running"})
		return true
	}
	ctx, cancel := context.WithDeadline(context.Background(), q.Deadline)
	h.active[q.RequestID] = cancel
	h.mu.Unlock()

	go func() {
		defer cancel()
		defer func() {
			h.mu.Lock()
			delete(h.active, q.RequestID)
			h.mu.Unlock()
		}()

		result := v2.ContainersResult{RequestID: q.RequestID}
		if !h.allowed() {
			result.Error = "host container management permission is disabled"
			report(result)
			return
		}
		if q.Deadline.IsZero() || h.now().Sub(q.Deadline) < -containerDeadlineMax || ctx.Err() != nil {
			result.Error = "container request expired"
			report(result)
			return
		}
		if !containerRequestIsReadOnly(q.Action, q.Payload) {
			if err := h.acceptMutation(q.RequestID, q.Action); err != nil {
				result.Error = err.Error()
				report(result)
				return
			}
		}
		data, err := h.execute(ctx, q.Action, q.Payload)
		result.Data = data
		if err != nil {
			result.Error = err.Error()
		}
		if len(result.Data) > containerResultLimit {
			result.Data = nil
			result.Error = "container result exceeds limit"
		}
		report(result)
	}()
	return true
}

func (h *sidecarContainersHandler) acceptMutation(requestID, action string) error {
	if err := os.MkdirAll(h.journal, 0700); err != nil {
		return errors.New("cannot persist operation acceptance")
	}
	marker := filepath.Join(h.journal, requestID)
	f, err := os.OpenFile(marker, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return errors.New("operation already accepted; inspect host state, do not replay")
	}
	_, writeErr := f.WriteString(action)
	if writeErr == nil {
		writeErr = f.Sync()
	}
	closeErr := f.Close()
	if writeErr == nil {
		writeErr = closeErr
	}
	if writeErr == nil {
		directory, openErr := os.Open(h.journal)
		if openErr != nil {
			writeErr = openErr
		} else {
			writeErr = directory.Sync()
			_ = directory.Close()
		}
	}
	if writeErr != nil {
		return errors.New("cannot persist operation acceptance")
	}
	return nil
}

func containerRequestIsReadOnly(action string, payload json.RawMessage) bool {
	switch action {
	case "inventory", "resources", "container-stats", "container-logs", "container-compose-read", "container-compose-validate":
		return true
	case "compose":
		return composePayloadIsReadOnly(payload)
	default:
		return false
	}
}

func composePayloadIsReadOnly(payload json.RawMessage) bool {
	var q struct {
		Action string `json:"action"`
	}
	if json.Unmarshal(payload, &q) != nil {
		return false
	}
	switch q.Action {
	case "read", "validate", "logs", "backup-read":
		return true
	default:
		return false
	}
}
