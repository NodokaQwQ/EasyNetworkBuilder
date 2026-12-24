package agent

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	v2 "github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/protocol/v2"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/web/connection"
	"github.com/gorilla/websocket"
)

func TestEnqueueV2EventCoalescesNodemgtControl(t *testing.T) {
	uuid := "node-coalesce-nodemgt"
	t.Cleanup(func() { RemoveV2EventQueue(uuid) })

	EnqueueV2Event(uuid, v2.MethodNodemgtControl, map[string]any{
		"operation_id": "op-apply-1",
		"kind":         "applyConfig",
	})
	EnqueueV2Event(uuid, v2.MethodNodemgtControl, map[string]any{
		"operation_id": "op-apply-2",
		"kind":         "applyConfig",
	})
	EnqueueV2Event(uuid, v2.MethodNodemgtControl, map[string]any{
		"operation_id": "op-revoke-1",
		"kind":         "revokeUser",
	})
	EnqueueV2Event(uuid, v2.MethodNodemgtControl, map[string]any{
		"operation_id": "op-revoke-1",
		"kind":         "revokeUser",
	})
	EnqueueV2Event(uuid, v2.MethodNodemgtControl, map[string]any{
		"operation_id": "op-revoke-2",
		"kind":         "revokeUser",
	})

	events := PeekV2Events(uuid)
	if len(events) != 3 {
		t.Fatalf("expected 3 coalesced nodemgt.control events (latest applyConfig + 2 distinct revokeUser), got %d: %+v", len(events), events)
	}
}

func TestDispatchV2EventLiveWebSocketIncludesID(t *testing.T) {
	uuid := "node-dispatch-live-id"
	t.Cleanup(func() {
		DeleteConnectedClients(uuid)
		RemoveV2EventQueue(uuid)
	})

	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	ready := make(chan struct{})
	done := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		conn := connection.NewSafeConn(raw)
		defer conn.Close()
		SetConnectedClients(uuid, conn)
		close(ready)
		<-done
	}))
	defer srv.Close()
	defer close(done)

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
	clientConn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial ws: %v", err)
	}
	defer clientConn.Close()
	<-ready

	if !DispatchV2Event(uuid, v2.MethodNodemgtControl, map[string]any{"operation_id": "op-live-1", "kind": "coreCheck"}) {
		t.Fatal("expected live dispatch to succeed")
	}

	_ = clientConn.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, rawMsg, err := clientConn.ReadMessage()
	if err != nil {
		t.Fatalf("read ws frame: %v", err)
	}
	var req v2.Request
	if err := json.Unmarshal(rawMsg, &req); err != nil {
		t.Fatalf("unmarshal ws frame: %v", err)
	}
	id, ok := req.ID.(string)
	if !ok || id == "" {
		t.Fatalf("expected non-empty string id on live WS frame, got %#v", req.ID)
	}
}
