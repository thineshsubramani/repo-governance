package github

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/thineshsubramani/repo-governance/internal/policy"
)

func mock(t *testing.T, handler http.HandlerFunc) *Client {
	s := httptest.NewServer(handler)
	t.Cleanup(s.Close)
	c := New("test")
	c.base = s.URL
	return c
}

func TestPages(t *testing.T) {
	c := mock(t, func(w http.ResponseWriter, r *http.Request) {
		var q struct{ Variables map[string]any }
		if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
			t.Error(err)
		}
		if r.Header.Get("Authorization") != "Bearer test" || r.URL.Path != "/graphql" || q.Variables["privacy"] != "PUBLIC" || q.Variables["file"] != "HEAD:.github/workflows/ci.yml" {
			t.Error(q)
		}
		name, more := "one", true
		if q.Variables["cursor"] == "next" {
			name, more = "two", false
		}
		fmt.Fprintf(w, `{"data":{"repositoryOwner":{"repositories":{
   "totalCount":2, "nodes":[{"name":%q,"nameWithOwner":"test/%s","visibility":"PUBLIC","defaultBranchRef":{"name":"trunk"},
   "repositoryTopics":{"totalCount":1,"nodes":[{"topic":{"name":"infra"}}]},"workflow":{"__typename":"Blob"}}],
   "pageInfo":{"hasNextPage":%t,"endCursor":"next"}}}}}`, name, name, more)
	})
	rows, err := c.Inventory(t.Context(), policy.Config{Owner: "test", Workflow: "ci.yml"})
	if err != nil || len(rows) != 2 || rows[1].Name != "two" || rows[0].Topics[0] != "infra" || rows[0].Workflow != "present" {
		t.Fatal(rows, err)
	}
}

func TestRejectPartial(t *testing.T) {
	for _, result := range []string{`{"errors":[{"message":"denied"}]}`, `{"data":{"repositoryOwner":{"repositories":{"nodes":[{"name":"api","nameWithOwner":"test/api","visibility":"PUBLIC","repositoryTopics":{"totalCount":1}}]}}}}`} {
		c := mock(t, func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, result) })
		if _, err := c.Inventory(t.Context(), policy.Config{Owner: "test"}); err == nil {
			t.Fatal("accepted partial data")
		}
	}
}

func TestTopicReplacement(t *testing.T) {
	for _, drift := range []bool{false, true} {
		c := mock(t, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/repos/test/api/topics" {
				t.Error(r.URL)
			}
			switch r.Method {
			case "GET":
				fmt.Fprint(w, `{"names":["old"]}`)
			case "PUT":
				var v struct{ Names []string }
				if err := json.NewDecoder(r.Body).Decode(&v); err != nil || v.Names == nil || len(v.Names) != 0 || drift {
					t.Error("unexpected write", v)
				}
				fmt.Fprint(w, `{"names":[]}`)
			default:
				t.Error(r.Method)
			}
		})
		row := policy.Row{Repo: policy.Repo{Name: "api", Topics: []string{"old"}}}
		if drift {
			row.Topics = nil
		}
		if err := c.ReplaceTopics(t.Context(), "test", row); (err != nil) != drift {
			t.Fatal(err)
		}
	}
}
