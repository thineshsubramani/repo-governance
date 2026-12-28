package github

import (
	"context"
	"fmt"
	"strings"

	"github.com/thineshsubramani/repo-governance/internal/policy"
)

const inventoryQuery = `
query Inventory($owner:String!, $cursor:String, $file:String!, $privacy:RepositoryPrivacy) {
 repositoryOwner(login:$owner) {
  repositories(first:50, after:$cursor, privacy:$privacy, ownerAffiliations:[OWNER], orderBy:{field:NAME,direction:ASC}) {
   totalCount pageInfo {hasNextPage endCursor}
   nodes {
    name nameWithOwner visibility isArchived isFork pushedAt
    primaryLanguage {name}
    defaultBranchRef {name}
    issues(states:OPEN) {totalCount}
    pullRequests(states:OPEN) {totalCount}
    repositoryTopics(first:20) {totalCount nodes {topic {name}}}
    workflow:object(expression:$file) {__typename}
   }
  }
 }
}`

type named struct{ Name string }
type node struct {
	Name, NameWithOwner, Visibility, PushedAt string
	IsArchived, IsFork                        bool
	PrimaryLanguage, DefaultBranchRef         named
	Issues, PullRequests                      struct{ TotalCount int }
	RepositoryTopics                          struct {
		TotalCount int
		Nodes      []struct{ Topic named }
	}
	Workflow *struct {
		Type string `json:"__typename"`
	}
}

func (n node) repo() policy.Repo {
	r := policy.Repo{Name: n.Name, Visibility: n.Visibility, Language: n.PrimaryLanguage.Name,
		Branch: n.DefaultBranchRef.Name, Pushed: n.PushedAt, Issues: n.Issues.TotalCount, PRs: n.PullRequests.TotalCount,
		Fork: n.IsFork, Archived: n.IsArchived, Workflow: "missing"}
	if n.DefaultBranchRef.Name == "" {
		r.Workflow = "no branch"
	} else if n.Workflow != nil && n.Workflow.Type == "Blob" {
		r.Workflow = "present"
	}
	for _, item := range n.RepositoryTopics.Nodes {
		r.Topics = append(r.Topics, item.Topic.Name)
	}
	return r
}

type page struct {
	Data struct {
		RepositoryOwner *struct {
			Repositories struct {
				PageInfo struct {
					HasNextPage bool
					EndCursor   string
				}
				TotalCount int
				Nodes      []node
			}
		}
	}
	Errors []struct{ Message string }
}

// Inventory returns no results on partial GraphQL errors or incomplete topics.
func (c *Client) Inventory(ctx context.Context, cfg policy.Config) ([]policy.Repo, error) {
	vars := map[string]any{"owner": cfg.Owner, "file": "HEAD:.github/workflows/" + cfg.Workflow}
	if !cfg.IncludePrivate {
		vars["privacy"] = "PUBLIC"
	}
	var result []policy.Repo
	seen := map[string]bool{}
	for {
		var p page
		if err := c.request(ctx, "POST", "/graphql", map[string]any{"query": inventoryQuery, "variables": vars}, &p); err != nil {
			return nil, err
		}
		if len(p.Errors) > 0 {
			return nil, fmt.Errorf("GraphQL: %s", p.Errors[0].Message)
		}
		if p.Data.RepositoryOwner == nil {
			return nil, fmt.Errorf("owner unavailable")
		}
		repos := p.Data.RepositoryOwner.Repositories
		for _, n := range repos.Nodes {
			if n.Name == "" || !strings.EqualFold(cfg.Owner+"/"+n.Name, n.NameWithOwner) || n.Visibility == "" || seen[n.Name] ||
				n.RepositoryTopics.TotalCount != len(n.RepositoryTopics.Nodes) {
				return nil, fmt.Errorf("unexpected, duplicate or incomplete repository in inventory")
			}
			seen[n.Name] = true
			result = append(result, n.repo())
		}
		if !repos.PageInfo.HasNextPage {
			if len(result) != repos.TotalCount {
				return nil, fmt.Errorf("incomplete inventory: got %d of %d repositories", len(result), repos.TotalCount)
			}
			return result, nil
		}
		next := repos.PageInfo.EndCursor
		if next == "" || vars["cursor"] == next {
			return nil, fmt.Errorf("invalid GraphQL cursor")
		}
		vars["cursor"] = next
	}
}
