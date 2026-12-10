package sub

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

// FetchPublicRuleText uses the same DNS-pinned, non-proxy transport and redirect
// checks as external subscriptions. Importing rules never contacts private hosts.
func FetchPublicRuleText(ctx context.Context, raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Fragment != "" {
		return "", fmt.Errorf("invalid public rule set URL")
	}
	if err := guardFetchURL(u); err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return "", fmt.Errorf("invalid public rule set URL")
	}
	client := *extraHTTPClient
	client.CheckRedirect = func(next *http.Request, via []*http.Request) error {
		if next.URL.User != nil || next.URL.Fragment != "" {
			return fmt.Errorf("invalid public rule set redirect")
		}
		return extraHTTPClient.CheckRedirect(next, via)
	}
	resp, err := client.Do(req)
	if err != nil {
		if errors.Is(err, errBlockedFetchAddress) {
			return "", fmt.Errorf("public rule set fetch blocked a private or reserved DNS address; check the Head resolver")
		}
		return "", fmt.Errorf("public rule set fetch failed; check its public address and availability")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("public rule set fetch returned HTTP %d", resp.StatusCode)
	}
	const limit = 1 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return "", fmt.Errorf("public rule set response could not be read")
	}
	if len(data) > limit {
		return "", fmt.Errorf("public rule set exceeds 1 MiB")
	}
	return string(data), nil
}
