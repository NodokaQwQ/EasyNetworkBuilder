package sidecar

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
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

func TestEnsureSocketRejectsRegularFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "not-socket")
	if err := os.WriteFile(path, []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := EnsureSocket(path); err == nil {
		t.Fatal("regular file accepted as sidecar socket")
	}
}
