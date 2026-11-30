package control

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"sync"
	"time"
)

var CoreVersionPattern = regexp.MustCompile(`^v?[0-9]+\.[0-9]+\.[0-9]+(?:[-+][A-Za-z0-9.-]+)?$`)

type CoreRelease struct {
	Version     string    `json:"tag_name"`
	Prerelease  bool      `json:"prerelease"`
	Draft       bool      `json:"draft"`
	URL         string    `json:"html_url"`
	PublishedAt time.Time `json:"published_at"`
}

var coreFeedCache struct {
	sync.Mutex
	entries map[string]struct {
		Rows []CoreRelease
		At   time.Time
	}
}

func OfficialCoreReleases(ctx context.Context, core string, page int, force bool) ([]CoreRelease, time.Time, error) {
	repo := ""
	switch core {
	case "xray":
		repo = "XTLS/Xray-core"
	case "sing-box":
		repo = "SagerNet/sing-box"
	default:
		return nil, time.Time{}, fmt.Errorf("invalid core")
	}
	if page < 1 || page > 100 {
		return nil, time.Time{}, fmt.Errorf("invalid page")
	}
	key := fmt.Sprintf("%s:%d", core, page)
	coreFeedCache.Lock()
	cached := coreFeedCache.entries[key]
	coreFeedCache.Unlock()
	if !force && time.Since(cached.At) < 10*time.Minute {
		return cached.Rows, cached.At, nil
	}
	req, err := http.NewRequestWithContext(ctx, "GET", fmt.Sprintf("https://api.github.com/repos/%s/releases?per_page=30&page=%d", repo, page), nil)
	if err != nil {
		return nil, time.Time{}, err
	}
	req.Header.Set("User-Agent", "ENB-core-manager")
	client := &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return fmt.Errorf("release redirect refused") }}
	resp, err := client.Do(req)
	if err != nil {
		return nil, time.Time{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, time.Time{}, fmt.Errorf("official version list: HTTP %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20+1))
	if err != nil || len(raw) > 8<<20 {
		return nil, time.Time{}, fmt.Errorf("invalid release response")
	}
	var all []CoreRelease
	if err = json.Unmarshal(raw, &all); err != nil {
		return nil, time.Time{}, err
	}
	rows := []CoreRelease{}
	for _, r := range all {
		if !r.Draft && len(r.Version) < 80 && CoreVersionPattern.MatchString(r.Version) {
			rows = append(rows, r)
		}
	}
	at := time.Now().UTC()
	coreFeedCache.Lock()
	if coreFeedCache.entries == nil {
		coreFeedCache.entries = map[string]struct {
			Rows []CoreRelease
			At   time.Time
		}{}
	}
	coreFeedCache.entries[key] = struct {
		Rows []CoreRelease
		At   time.Time
	}{rows, at}
	coreFeedCache.Unlock()
	return rows, at, nil
}
