package client

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/database/dbcore"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/database/metricstore"
	nodemgtstore "github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/nodemgt/store"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/pkg/metric"
	v2 "github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/protocol/v2"
	agent_runtime "github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/web/agent"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/web/connection"
	"github.com/gorilla/websocket"
)

func setupTestMetricStore(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	dsn := fmt.Sprintf("file:v2-reliability-%d?mode=memory&cache=shared", time.Now().UnixNano())
	s, err := metric.Open(ctx, metric.SQLite(dsn, metric.WithMaxOpenConns(1)))
	if err != nil {
		t.Fatalf("open test metric store: %v", err)
	}
	if err := metricstore.EnsureBuiltinMetricDefinitions(ctx, s); err != nil {
		_ = s.Close()
		t.Fatalf("ensure builtin metric definitions: %v", err)
	}
	restore := metricstore.SwapStoreForTest(s)
	t.Cleanup(func() {
		restore()
		_ = s.Close()
	})
}

func TestPushQueuedV2EventsRetainsEventsUntilAcked(t *testing.T) {
	ensurePresenceTestDB(t)
	setupTestMetricStore(t)
	uuid := "node-push-retain-ack"
	t.Cleanup(func() {
		agent_runtime.RemoveV2EventQueue(uuid)
		agent_runtime.DeleteConnectedClients(uuid)
	})

	ctrlEvent := agent_runtime.EnqueueV2Event(uuid, v2.MethodNodemgtControl, map[string]any{
		"operation_id": "op-retain-1",
		"kind":         "applyConfig",
	})
	if ctrlEvent.ID == "" {
		t.Fatal("expected control event to be enqueued")
	}

	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	pushed := make(chan bool, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			pushed <- false
			return
		}
		conn := connection.NewSafeConn(raw)
		defer conn.Close()
		pushed <- pushQueuedV2Events(conn, uuid)
		time.Sleep(50 * time.Millisecond)
	}))
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
	clientConn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial ws: %v", err)
	}
	defer clientConn.Close()

	_ = clientConn.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, rawMsg, err := clientConn.ReadMessage()
	if err != nil {
		t.Fatalf("read pushed event: %v", err)
	}
	var got v2.Request
	if err := json.Unmarshal(rawMsg, &got); err != nil {
		t.Fatalf("unmarshal pushed event: %v", err)
	}
	if got.Method != v2.MethodNodemgtControl || got.ID != ctrlEvent.ID {
		t.Fatalf("unexpected pushed frame: method=%q id=%v wantID=%q", got.Method, got.ID, ctrlEvent.ID)
	}
	if ok := <-pushed; !ok {
		t.Fatal("pushQueuedV2Events returned false")
	}

	remaining := agent_runtime.PeekV2Events(uuid)
	if len(remaining) != 1 || remaining[0].ID != ctrlEvent.ID || !remaining[0].HandedOff {
		t.Fatalf("expected event to remain handed off in queue until ACK, got %+v", remaining)
	}

	// ACK via WebSocket agent.report (markPresence=false).
	resp := handleV2RPCWithPresence(uuid, v2.Request{
		JSONRPC: v2.Version,
		Method:  v2.MethodAgentReport,
		Params: v2.ReportParams{
			Report:      v2.Report{CPU: v2.CPUReport{Usage: 10}},
			AckEventIDs: []string{ctrlEvent.ID},
		},
	}, false, false)
	if resp.Error != nil {
		t.Fatalf("ws agent.report failed: %+v", resp.Error)
	}
	if after := agent_runtime.PeekV2Events(uuid); len(after) != 0 {
		t.Fatalf("expected ACKed event to be removed, got %+v", after)
	}
}

func TestWebSocketReportAndPullDoNotMarkQueuedEventsHandedOff(t *testing.T) {
	ensurePresenceTestDB(t)
	setupTestMetricStore(t)
	uuid := "node-ws-no-handoff"
	t.Cleanup(func() {
		agent_runtime.RemoveV2EventQueue(uuid)
	})

	execEvent := agent_runtime.EnqueueV2Event(uuid, v2.MethodAgentExec, v2.ExecParams{
		TaskID:  "task-unpushed",
		Command: "echo hi",
	})
	if execEvent.ID == "" {
		t.Fatal("expected exec event to be enqueued")
	}

	reportResp := handleV2RPCWithPresence(uuid, v2.Request{
		JSONRPC: v2.Version,
		Method:  v2.MethodAgentReport,
		Params: v2.ReportParams{
			Report: v2.Report{CPU: v2.CPUReport{Usage: 5}},
		},
	}, false, false)
	if reportResp.Error != nil {
		t.Fatalf("ws report error: %+v", reportResp.Error)
	}

	pullResp := handleV2RPCWithPresence(uuid, v2.Request{
		JSONRPC: v2.Version,
		ID:      "pull-ws-1",
		Method:  v2.MethodAgentPull,
		Params:  v2.PullParams{Capabilities: []string{"exec"}},
	}, false, false)
	if pullResp.Error != nil {
		t.Fatalf("ws pull error: %+v", pullResp.Error)
	}

	remaining := agent_runtime.PeekV2Events(uuid)
	if len(remaining) != 1 {
		t.Fatalf("expected 1 queued event, got %d", len(remaining))
	}
	if remaining[0].HandedOff {
		t.Fatal("WS agent.report / agent.pull must not mark unpushed events HandedOff")
	}
}

func TestNodemgtControlResultAcksEventID(t *testing.T) {
	ensurePresenceTestDB(t)
	if err := nodemgtstore.New(dbcore.GetDBInstance()).Migrate(); err != nil {
		t.Fatalf("migrate nodemgt store: %v", err)
	}
	uuid := "node-ctrl-result-ack"
	t.Cleanup(func() {
		agent_runtime.RemoveV2EventQueue(uuid)
	})

	ev := agent_runtime.EnqueueV2Event(uuid, v2.MethodNodemgtControl, map[string]any{
		"operation_id": "op-core-status",
		"kind":         "coreCheck",
	})
	resp := handleV2RPCWithPresence(uuid, v2.Request{
		JSONRPC: v2.Version,
		ID:      "ctrl-1",
		Method:  v2.MethodNodemgtControlResult,
		Params: map[string]any{
			"core_status": []map[string]any{{"core": "xray", "installed": false}},
			"event_id":    ev.ID,
		},
	}, false, false)
	if resp.Error != nil {
		t.Fatalf("controlResult failed: %+v", resp.Error)
	}
	if after := agent_runtime.PeekV2Events(uuid); len(after) != 0 {
		t.Fatalf("expected nodemgt.controlResult event_id to ACK queued event, got %+v", after)
	}
}

func TestIngestReportClampsTinyCPUOvershoot(t *testing.T) {
	ensurePresenceTestDB(t)
	setupTestMetricStore(t)
	uuid := "node-cpu-clamp"
	t.Cleanup(func() {
		clearPostPresence(uuid)
		agent_runtime.DeleteConnectedClients(uuid)
	})
	if err := ingestReport(uuid, v2.Report{
		CPU:  v2.CPUReport{Usage: 100.0004},
		Load: v2.LoadReport{Load1: 1.5, Load5: 1.2, Load15: 0.9},
	}, false); err != nil {
		t.Fatalf("expected tiny CPU overshoot to be clamped, got error: %v", err)
	}
}
