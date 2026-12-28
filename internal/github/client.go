// Package github owns the wire formats, pagination and remote mutations.
package github

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/thineshsubramani/repo-governance/internal/policy"
)

type Client struct {
	base, token string
	http        *http.Client
}

func New(token string) *Client {
	return &Client{"https://api.github.com", token, &http.Client{
		Timeout:       30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func (c *Client) request(ctx context.Context, method, path string, in, out any) error {
	var body bytes.Buffer
	if in != nil {
		if err := json.NewEncoder(&body).Encode(in); err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, &body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "repo-governance")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s %s: %s (request %s)", method, path, resp.Status, resp.Header.Get("X-GitHub-Request-Id"))
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// ReplaceTopics uses GitHub's full-set endpoint. Check for drift immediately
// before writing and verify the returned set. GitHub has no atomic topic CAS.
func (c *Client) ReplaceTopics(ctx context.Context, owner string, row policy.Row) error {
	path := "/repos/" + owner + "/" + row.Name + "/topics"
	var current, updated struct{ Names []string }
	if err := c.request(ctx, "GET", path, nil, &current); err != nil {
		return err
	}
	if current.Names == nil {
		return fmt.Errorf("missing current topics")
	}
	slices.Sort(current.Names)
	if !slices.Equal(current.Names, row.Topics) {
		return fmt.Errorf("topics changed since discovery, rerun plan")
	}
	names := append([]string{}, row.Desired...)
	if err := c.request(ctx, "PUT", path, map[string][]string{"names": names}, &updated); err != nil {
		return err
	}
	slices.Sort(updated.Names)
	if updated.Names == nil || !slices.Equal(updated.Names, names) {
		return fmt.Errorf("GitHub returned unexpected topics")
	}
	return nil
}
