package inboundcfg

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// ValidateXHTTPExtra checks the public Extra object without importing the core.
// Unknown keys are retained for forward compatibility with newer Xray versions.
// Host, path and mode belong to the outer xhttpSettings, not Extra.
func ValidateXHTTPExtra(extra map[string]any, mode string) error {
	bad := func(key string) error { return fmt.Errorf("invalid xhttp_extra.%s", key) }
	for _, key := range []string{"host", "path", "mode", "extra"} {
		if _, ok := extra[key]; ok {
			return bad(key)
		}
	}
	if mode != "" && mode != "auto" && mode != "packet-up" && mode != "stream-up" && mode != "stream-one" {
		return fmt.Errorf("invalid XHTTP mode")
	}
	for _, key := range []string{"xPaddingBytes", "scMaxEachPostBytes", "scMinPostsIntervalMs", "scStreamUpServerSecs", "sessionIDLength", "uplinkChunkSize"} {
		if v, ok := extra[key]; ok {
			min, _, valid := xhttpRange(v)
			if !valid || min < 0 || (key == "xPaddingBytes" && min <= 0) {
				return bad(key)
			}
		}
	}
	for _, key := range []string{"xPaddingObfsMode", "noGRPCHeader", "noSSEHeader"} {
		if v, ok := extra[key]; ok {
			if _, valid := v.(bool); !valid {
				return bad(key)
			}
		}
	}
	for _, key := range []string{"xPaddingKey", "xPaddingHeader", "sessionIDKey", "sessionIDTable", "seqKey", "uplinkDataKey", "uplinkHTTPMethod"} {
		if v, ok := extra[key]; ok {
			if _, valid := v.(string); !valid {
				return bad(key)
			}
		}
	}
	enums := map[string][]string{
		"xPaddingPlacement":   {"", "cookie", "header", "query", "queryInHeader"},
		"xPaddingMethod":      {"", "repeat-x", "tokenish"},
		"sessionIDPlacement":  {"", "path", "cookie", "header", "query"},
		"seqPlacement":        {"", "path", "cookie", "header", "query"},
		"uplinkDataPlacement": {"", "auto", "body", "cookie", "header"},
	}
	for key, values := range enums {
		if v, ok := extra[key]; ok {
			text, valid := v.(string)
			found := false
			for _, allowed := range values {
				found = found || text == allowed
			}
			if !valid || !found {
				return bad(key)
			}
		}
	}
	if mode != "packet-up" {
		placement, _ := extra["uplinkDataPlacement"].(string)
		method, _ := extra["uplinkHTTPMethod"].(string)
		if placement == "cookie" || placement == "header" || strings.EqualFold(method, "GET") {
			return fmt.Errorf("xhttp_extra uplink header/cookie or GET requires packet-up mode")
		}
	}
	for _, key := range []string{"scMaxBufferedPosts", "serverMaxHeaderBytes"} {
		if v, ok := extra[key]; ok {
			n, valid := xhttpInteger(v)
			if !valid || n < 0 || (key == "serverMaxHeaderBytes" && n > math.MaxInt32) {
				return bad(key)
			}
		}
	}
	if v, ok := extra["headers"]; ok {
		headers, valid := v.(map[string]any)
		if !valid {
			return bad("headers")
		}
		for key, value := range headers {
			if _, valid := value.(string); !valid || strings.EqualFold(key, "host") {
				return bad("headers (use http_host for Host)")
			}
		}
	}
	for _, key := range []string{"downloadSettings", "h2Params"} {
		if v, ok := extra[key]; ok {
			if _, valid := v.(map[string]any); !valid {
				return bad(key)
			}
		}
	}
	if v, ok := extra["xmux"]; ok {
		xmux, valid := v.(map[string]any)
		if !valid {
			return bad("xmux")
		}
		for _, key := range []string{"maxConcurrency", "maxConnections", "cMaxReuseTimes", "hMaxRequestTimes", "hMaxReusableSecs"} {
			if v, ok := xmux[key]; ok {
				_, _, valid := xhttpRange(v)
				if !valid {
					return bad("xmux." + key)
				}
			}
		}
		if v, ok := xmux["hKeepAlivePeriod"]; ok {
			if _, valid := xhttpInteger(v); !valid {
				return bad("xmux.hKeepAlivePeriod")
			}
		}
		_, connections, _ := xhttpRange(xmux["maxConnections"])
		_, concurrency, _ := xhttpRange(xmux["maxConcurrency"])
		if connections > 0 && concurrency > 0 {
			return fmt.Errorf("xhttp_extra.xmux: maxConnections conflicts with maxConcurrency")
		}
	}
	return nil
}

func xhttpInteger(v any) (int64, bool) {
	switch n := v.(type) {
	case float64:
		if math.IsNaN(n) || math.IsInf(n, 0) || n < math.MinInt64 || n >= math.MaxInt64 || math.Trunc(n) != n {
			return 0, false
		}
		return int64(n), true
	case int:
		return int64(n), true
	case int64:
		return n, true
	case json.Number:
		i, err := n.Int64()
		return i, err == nil
	default:
		return 0, false
	}
}

func xhttpRange(v any) (int64, int64, bool) {
	if n, valid := xhttpInteger(v); valid {
		return n, n, n >= math.MinInt32 && n <= math.MaxInt32
	}
	text, ok := v.(string)
	if !ok {
		return 0, 0, false
	}
	// A leading minus belongs to the first number, not the range separator.
	start := 0
	if strings.HasPrefix(text, "-") {
		start = 1
	}
	parts := []string{text}
	if index := strings.Index(text[start:], "-"); index >= 0 {
		index += start
		parts = []string{text[:index], text[index+1:]}
	}
	min, err := strconv.ParseInt(parts[0], 10, 32)
	if err != nil {
		return 0, 0, false
	}
	max := min
	if len(parts) == 2 {
		max, err = strconv.ParseInt(parts[1], 10, 32)
	}
	if min > max {
		min, max = max, min
	}
	return min, max, err == nil
}
