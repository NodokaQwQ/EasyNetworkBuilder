package mcp

import (
	"fmt"
	"testing"
	"time"
)

func TestMCPDownloadsPruneExpiredAndCap(t *testing.T) {
	mcpDLMu.Lock()
	orig := mcpDLs
	mcpDLs = map[string]mcpDownloadRef{}
	mcpDLMu.Unlock()
	t.Cleanup(func() {
		mcpDLMu.Lock()
		mcpDLs = orig
		mcpDLMu.Unlock()
	})

	past := time.Now().UTC().Add(-time.Minute)
	rememberDownload("lease-1", "agent-1", "expired-1", past)
	if _, err := lookupDownload("lease-1", "expired-1"); err == nil {
		t.Fatal("expected expired download lookup to fail")
	}
	mcpDLMu.Lock()
	if len(mcpDLs) != 0 {
		mcpDLMu.Unlock()
		t.Fatalf("expected expired download to be deleted on lookup, got %d entries", len(mcpDLs))
	}
	mcpDLMu.Unlock()

	future := time.Now().UTC().Add(time.Hour)
	for i := 0; i < maxMCPDownloadRefs+25; i++ {
		rememberDownload("lease-cap", "agent-1", fmt.Sprintf("dl-%d", i), future.Add(time.Duration(i)*time.Second))
	}
	mcpDLMu.Lock()
	gotLen := len(mcpDLs)
	mcpDLMu.Unlock()
	if gotLen != maxMCPDownloadRefs {
		t.Fatalf("mcpDLs length = %d, want capped at %d", gotLen, maxMCPDownloadRefs)
	}
}
