package sidecar

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestCallRoundTripOverUnixSocket(t *testing.T) {
	path := filepath.Join(t.TempDir(), "helper.sock")
	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	go func() {
		conn, acceptErr := listener.Accept()
		if acceptErr != nil {
			return
		}
		defer conn.Close()
		var request Request
		if err := json.NewDecoder(bufio.NewReader(conn)).Decode(&request); err != nil {
			return
		}
		_ = json.NewEncoder(conn).Encode(Response{ID: request.ID, Method: "nodemgt.controlResult", Params: json.RawMessage(`{"status":"applied"}`)})
	}()

	response, err := Call(context.Background(), path, "op-1", "nodemgt.control", map[string]any{"kind": "applyConfig"})
	if err != nil {
		t.Fatal(err)
	}
	if response.Method != "nodemgt.controlResult" || string(response.Params) != `{"status":"applied"}` {
		t.Fatalf("response = %+v", response)
	}
}

func TestCallWithHandlerWaitsForMatchingResponseAndDeliversAsyncMessages(t *testing.T) {
	path := filepath.Join(t.TempDir(), "helper.sock")
	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	go func() {
		conn, acceptErr := listener.Accept()
		if acceptErr != nil {
			return
		}
		defer conn.Close()
		var request Request
		if err := json.NewDecoder(bufio.NewReader(conn)).Decode(&request); err != nil {
			return
		}
		encoder := json.NewEncoder(conn)
		_ = encoder.Encode(AsyncMessage{Method: "nodemgt.usage", Params: json.RawMessage(`{"bytes":42}`)})
		_ = encoder.Encode(AsyncMessage{ID: "presence-1", Method: "nodemgt.presence", Params: json.RawMessage(`{"online":true}`)})
		_ = encoder.Encode(AsyncMessage{ID: "other-request", Method: "other.result", Params: json.RawMessage(`{"ignored":true}`)})
		_ = encoder.Encode(Response{ID: request.ID, Method: "nodemgt.controlResult", Params: json.RawMessage(`{"status":"applied"}`)})
	}()

	var messages []AsyncMessage
	response, err := CallWithHandler(context.Background(), path, "op-2", "nodemgt.control", nil, func(message AsyncMessage) {
		messages = append(messages, message)
	})
	if err != nil {
		t.Fatal(err)
	}
	if response.ID != "op-2" || response.Method != "nodemgt.controlResult" {
		t.Fatalf("response = %+v", response)
	}
	want := []AsyncMessage{
		{Method: "nodemgt.usage", Params: json.RawMessage(`{"bytes":42}`)},
		{ID: "presence-1", Method: "nodemgt.presence", Params: json.RawMessage(`{"online":true}`)},
	}
	if !reflect.DeepEqual(messages, want) {
		t.Fatalf("async messages = %+v, want %+v", messages, want)
	}
}

func TestIsAsyncMethod(t *testing.T) {
	for _, method := range []string{"nodemgt.usage", "nodemgt.presence", "core_status"} {
		if !IsAsyncMethod(method) {
			t.Fatalf("IsAsyncMethod(%q) = false", method)
		}
	}
	if IsAsyncMethod("nodemgt.controlResult") {
		t.Fatal("synchronous sidecar result classified as asynchronous")
	}
}

func TestEnsureSocketRejectsRegularFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "not-socket")
	if err := os.WriteFile(path, []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := EnsureSocket(path); err == nil {
		t.Fatal("regular file accepted as sidecar socket")
	}
}
