package remote

import (
	"bytes"
	"testing"
)

func TestAppendMCPOutputInPlaceWindow(t *testing.T) {
	s := &remoteSession{}
	chunk := bytes.Repeat([]byte("A"), mcpTerminalOutputLimit/2)
	appendMCPOutput(s, chunk)
	appendMCPOutput(s, bytes.Repeat([]byte("B"), mcpTerminalOutputLimit/2))
	if len(s.mcpOut) != mcpTerminalOutputLimit || s.mcpBase != 0 {
		t.Fatalf("unexpected state at exact limit: len=%d base=%d", len(s.mcpOut), s.mcpBase)
	}

	tail := []byte("TAIL1234")
	appendMCPOutput(s, tail)
	if len(s.mcpOut) != mcpTerminalOutputLimit {
		t.Fatalf("len(mcpOut) = %d, want %d", len(s.mcpOut), mcpTerminalOutputLimit)
	}
	if s.mcpBase != len(tail) {
		t.Fatalf("mcpBase = %d, want %d", s.mcpBase, len(tail))
	}
	if !bytes.HasSuffix(s.mcpOut, tail) {
		t.Fatalf("expected mcpOut to end with %q", tail)
	}

	huge := append(bytes.Repeat([]byte("X"), mcpTerminalOutputLimit), []byte("END")...)
	appendMCPOutput(s, huge)
	if len(s.mcpOut) != mcpTerminalOutputLimit {
		t.Fatalf("len(mcpOut) after huge write = %d, want %d", len(s.mcpOut), mcpTerminalOutputLimit)
	}
	if !bytes.HasSuffix(s.mcpOut, []byte("END")) {
		t.Fatal("expected huge write to keep latest suffix")
	}
}
