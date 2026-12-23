package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	v2 "github.com/NodokaQwQ/EasyNetworkBuilder/node/protocol/v2"
)

const testContainerRequestID = "01234567-89ab-cdef-0123-456789abcdef"

func containerParams(t *testing.T, requestID, action string, deadline time.Time, payload any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	params, err := json.Marshal(v2.ContainersRequest{
		RequestID: requestID,
		Action:    action,
		Deadline:  deadline,
		Payload:   b,
	})
	if err != nil {
		t.Fatal(err)
	}
	return params
}

func testContainersHandler(t *testing.T) *sidecarContainersHandler {
	t.Helper()
	h := newSidecarContainersHandler()
	h.journal = filepath.Join(t.TempDir(), "container-requests")
	h.allowed = func() bool { return true }
	h.now = time.Now
	return h
}

func receiveContainerResult(t *testing.T, results <-chan v2.ContainersResult) v2.ContainersResult {
	t.Helper()
	select {
	case result := <-results:
		return result
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for container result")
		return v2.ContainersResult{}
	}
}

func waitContainerIdle(t *testing.T, h *sidecarContainersHandler) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		h.mu.Lock()
		idle := len(h.active) == 0
		h.mu.Unlock()
		if idle {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("container handler did not become idle")
}

func TestSidecarContainersRejectsInvalidAndPreservesPermissionAndDeadlineErrors(t *testing.T) {
	h := testContainersHandler(t)
	h.allowed = func() bool { return false }
	var got []v2.ContainersResult
	var mu sync.Mutex
	report := func(result v2.ContainersResult) {
		mu.Lock()
		got = append(got, result)
		mu.Unlock()
	}

	if !h.handle(v2.MethodAgentContainers, containerParams(t, "not-a-uuid", "inventory", time.Now().Add(time.Minute), nil), report) {
		t.Fatal("invalid request was not accepted by transport")
	}
	time.Sleep(10 * time.Millisecond)
	mu.Lock()
	if len(got) != 0 {
		t.Fatalf("invalid request produced result: %+v", got)
	}
	mu.Unlock()

	if !h.handle(v2.MethodAgentContainers, containerParams(t, testContainerRequestID, "inventory", time.Now().Add(10*time.Minute), nil), report) {
		t.Fatal("request was not accepted by transport")
	}
	waitContainerIdle(t, h)
	mu.Lock()
	if len(got) != 1 || got[0].Error != "host container management permission is disabled" {
		mu.Unlock()
		t.Fatalf("permission result = %+v", got)
	}
	mu.Unlock()

	h.allowed = func() bool { return true }
	got = nil
	if !h.handle(v2.MethodAgentContainers, containerParams(t, testContainerRequestID, "inventory", time.Now().Add(10*time.Minute), nil), report) {
		t.Fatal("request was not accepted by transport")
	}
	waitContainerIdle(t, h)
	if len(got) != 1 || got[0].Error != "container request expired" {
		t.Fatalf("deadline result = %+v", got)
	}
}

func TestSidecarContainersAreSerializedAndCancellationIsForwarded(t *testing.T) {
	h := testContainersHandler(t)
	started := make(chan struct{})
	h.execute = func(ctx context.Context, _ string, _ json.RawMessage) (json.RawMessage, error) {
		close(started)
		<-ctx.Done()
		return nil, ctx.Err()
	}
	results := make(chan v2.ContainersResult, 3)
	report := func(result v2.ContainersResult) { results <- result }
	first := containerParams(t, testContainerRequestID, "container-stop", time.Now().Add(time.Minute), nil)
	secondID := "11234567-89ab-cdef-0123-456789abcdef"
	second := containerParams(t, secondID, "inventory", time.Now().Add(time.Minute), nil)
	if !h.handle(v2.MethodAgentContainers, first, report) {
		t.Fatal("first request was not accepted")
	}
	<-started
	if !h.handle(v2.MethodAgentContainers, first, report) {
		t.Fatal("duplicate request was not accepted by transport")
	}
	if !h.handle(v2.MethodAgentContainers, second, report) {
		t.Fatal("busy request was not accepted")
	}
	busy := receiveContainerResult(t, results)
	if busy.RequestID != secondID || busy.Error != "another host container operation is running" {
		t.Fatalf("busy result = %+v", busy)
	}
	if !h.handle(v2.MethodAgentContainersCancel, containerParams(t, testContainerRequestID, "", time.Time{}, nil), report) {
		t.Fatal("cancel was not accepted")
	}
	canceled := receiveContainerResult(t, results)
	if canceled.RequestID != testContainerRequestID || canceled.Error != context.Canceled.Error() {
		t.Fatalf("cancel result = %+v", canceled)
	}
	waitContainerIdle(t, h)
	select {
	case extra := <-results:
		t.Fatalf("duplicate request produced result: %+v", extra)
	default:
	}
}

func TestSidecarContainersReadOnlyAndMutationIdempotency(t *testing.T) {
	h := testContainersHandler(t)
	var calls int
	h.execute = func(context.Context, string, json.RawMessage) (json.RawMessage, error) {
		calls++
		return json.RawMessage(`{"ok":true}`), nil
	}
	results := make(chan v2.ContainersResult, 3)
	report := func(result v2.ContainersResult) { results <- result }
	readOnlyID := testContainerRequestID
	if !h.handle(v2.MethodAgentContainers, containerParams(t, readOnlyID, "inventory", time.Now().Add(time.Minute), nil), report) {
		t.Fatal("read-only request was not accepted")
	}
	if result := receiveContainerResult(t, results); result.Error != "" || string(result.Data) != `{"ok":true}` {
		t.Fatalf("read-only result = %+v", result)
	}
	if _, err := os.Stat(filepath.Join(h.journal, readOnlyID)); !os.IsNotExist(err) {
		t.Fatalf("read-only request created marker: %v", err)
	}
	waitContainerIdle(t, h)

	mutationID := "21234567-89ab-cdef-0123-456789abcdef"
	if !h.handle(v2.MethodAgentContainers, containerParams(t, mutationID, "container-start", time.Now().Add(time.Minute), nil), report) {
		t.Fatal("mutation was not accepted")
	}
	if result := receiveContainerResult(t, results); result.Error != "" {
		t.Fatalf("mutation result = %+v", result)
	}
	waitContainerIdle(t, h)
	marker := filepath.Join(h.journal, mutationID)
	data, err := os.ReadFile(marker)
	if err != nil || string(data) != "container-start" {
		t.Fatalf("mutation marker = %q, err=%v", data, err)
	}
	if !h.handle(v2.MethodAgentContainers, containerParams(t, mutationID, "container-start", time.Now().Add(time.Minute), nil), report) {
		t.Fatal("replay was not accepted by transport")
	}
	replay := receiveContainerResult(t, results)
	if replay.Error != "operation already accepted; inspect host state, do not replay" || calls != 2 {
		t.Fatalf("replay result=%+v calls=%d", replay, calls)
	}
}

func TestSidecarContainersPreserveManagerErrorsAndResultLimit(t *testing.T) {
	h := testContainersHandler(t)
	h.execute = func(context.Context, string, json.RawMessage) (json.RawMessage, error) {
		return nil, errors.New("manager failure")
	}
	results := make(chan v2.ContainersResult, 1)
	if !h.handle(v2.MethodAgentContainers, containerParams(t, testContainerRequestID, "inventory", time.Now().Add(time.Minute), nil), func(result v2.ContainersResult) { results <- result }) {
		t.Fatal("request was not accepted")
	}
	if result := receiveContainerResult(t, results); result.Error != "manager failure" {
		t.Fatalf("manager error result = %+v", result)
	}
	waitContainerIdle(t, h)

	h.execute = func(context.Context, string, json.RawMessage) (json.RawMessage, error) {
		return json.RawMessage(strings.Repeat("x", containerResultLimit+1)), nil
	}
	if !h.handle(v2.MethodAgentContainers, containerParams(t, "31234567-89ab-cdef-0123-456789abcdef", "inventory", time.Now().Add(time.Minute), nil), func(result v2.ContainersResult) { results <- result }) {
		t.Fatal("large result request was not accepted")
	}
	result := receiveContainerResult(t, results)
	if result.Error != "container result exceeds limit" || result.Data != nil {
		t.Fatalf("large result = %+v", result)
	}
}

type sidecarTestRuntime struct{}

func (sidecarTestRuntime) HandleControl(any, string) bool { return true }

func TestSidecarContainersSocketResultUsesAgentContainersResult(t *testing.T) {
	h := testContainersHandler(t)
	h.execute = func(context.Context, string, json.RawMessage) (json.RawMessage, error) {
		return json.RawMessage(`{"containers":[]}`), nil
	}
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	b := &bridge{pending: map[string]string{}}
	go serveConnection(ctx, b, sidecarTestRuntime{}, h, server)

	params := containerParams(t, testContainerRequestID, "inventory", time.Now().Add(time.Minute), nil)
	req := fmt.Sprintf(`{"id":"socket-id","method":%q,"params":%s}`+"\n", v2.MethodAgentContainers, params)
	if _, err := client.Write([]byte(req)); err != nil {
		t.Fatal(err)
	}
	line, err := bufio.NewReader(client).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	var response struct {
		ID     string          `json:"id"`
		Method string          `json:"method"`
		Params json.RawMessage `json:"params"`
	}
	if err := json.Unmarshal([]byte(line), &response); err != nil {
		t.Fatal(err)
	}
	var result v2.ContainersResult
	if err := json.Unmarshal(response.Params, &result); err != nil {
		t.Fatal(err)
	}
	if response.ID != "socket-id" || response.Method != v2.MethodAgentContainersResult || result.RequestID != testContainerRequestID || string(result.Data) != `{"containers":[]}` {
		t.Fatalf("socket response = id=%q method=%q result=%+v", response.ID, response.Method, result)
	}
}
