package cmd

import "testing"

func TestParseHeadCgroupBytesAndPickLimit(t *testing.T) {
	if _, ok := parseHeadCgroupBytes("max\n"); ok {
		t.Fatal("max must not be treated as a finite cgroup limit")
	}
	if _, ok := parseHeadCgroupBytes("0"); ok {
		t.Fatal("zero must not be treated as a finite cgroup limit")
	}
	n, ok := parseHeadCgroupBytes("536870912\n")
	if !ok || n != 512<<20 {
		t.Fatalf("parseHeadCgroupBytes(512MiB) = %d, %v", n, ok)
	}
	if got := pickHeadMemoryLimit(512 << 20); got != (512<<20)*80/100 {
		t.Fatalf("pickHeadMemoryLimit(512MiB) = %d, want %d", got, (512<<20)*80/100)
	}
	if got := pickHeadMemoryLimit(64 << 20); got != (64<<20)*75/100 {
		t.Fatalf("pickHeadMemoryLimit(64MiB) = %d, want %d", got, (64<<20)*75/100)
	}
}
