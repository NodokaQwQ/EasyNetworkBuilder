package cmd

import (
	"math"
	"os"
	"runtime/debug"
	"strconv"
	"strings"

	logger "github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/utils/log"
)

const (
	headMinAutoMemoryLimit = 64 << 20
	headUnlimitedCgroup    = int64(math.MaxInt64 / 2)
)

// configureRuntimeMemory sets a conservative GOMEMLIMIT inside memory-limited
// containers when the operator did not provide GOMEMLIMIT explicitly.
func configureRuntimeMemory() {
	if strings.TrimSpace(os.Getenv("GOMEMLIMIT")) != "" {
		return
	}
	cgroupBytes, ok := readHeadCgroupMemoryLimit()
	if !ok {
		return
	}
	limit := pickHeadMemoryLimit(cgroupBytes)
	if limit <= 0 {
		return
	}
	debug.SetMemoryLimit(limit)
	logger.Infof("server", "Configured runtime GOMEMLIMIT=%dMiB from cgroup limit %dMiB", limit>>20, cgroupBytes>>20)
}

func pickHeadMemoryLimit(cgroupBytes int64) int64 {
	if cgroupBytes <= 0 {
		return 0
	}
	limit := cgroupBytes * 80 / 100
	if limit < headMinAutoMemoryLimit {
		if cgroupBytes > headMinAutoMemoryLimit {
			limit = headMinAutoMemoryLimit
		} else {
			limit = cgroupBytes * 75 / 100
		}
	}
	return limit
}

func readHeadCgroupMemoryLimit() (int64, bool) {
	for _, path := range []string{
		"/sys/fs/cgroup/memory.max",
		"/sys/fs/cgroup/memory/memory.limit_in_bytes",
	} {
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		if n, ok := parseHeadCgroupBytes(string(raw)); ok {
			return n, true
		}
	}
	return 0, false
}

func parseHeadCgroupBytes(raw string) (int64, bool) {
	s := strings.TrimSpace(raw)
	if s == "" || strings.EqualFold(s, "max") {
		return 0, false
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n <= 0 || n >= headUnlimitedCgroup {
		return 0, false
	}
	return n, true
}
