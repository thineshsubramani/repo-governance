package policy

import (
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
)

type Repo struct {
	Name, Visibility, Language, Branch, Pushed, Workflow string
	Issues, PRs                                          int
	Fork, Archived                                       bool
	Topics                                               []string
}

type Row struct {
	Repo
	Groups, Desired []string
}

func (r Row) Changed() bool { return !slices.Equal(r.Topics, r.Desired) }

func matches(patterns []string, name string) bool {
	for _, p := range patterns {
		if ok, _ := path.Match(strings.ToLower(p), strings.ToLower(name)); ok {
			return true
		}
	}
	return false
}

func (g Group) matches(r Repo) bool {
	return (len(g.Repos) == 0 || matches(g.Repos, r.Name)) &&
		(len(g.Languages) == 0 || slices.ContainsFunc(g.Languages, func(l string) bool { return strings.EqualFold(l, r.Language) }))
}

// Merge all matching rules at once so YAML order cannot hide a conflict.
func desired(current []string, groups []Group) ([]string, error) {
	result, add, remove := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, t := range current {
		result[t] = true
	}
	for _, g := range groups {
		for _, t := range g.Add {
			add[t] = true
		}
		for _, t := range g.Remove {
			remove[t] = true
		}
	}
	for t := range add {
		if remove[t] {
			return nil, fmt.Errorf("conflicting rules for %q", t)
		}
		result[t] = true
	}
	for t := range remove {
		delete(result, t)
	}
	if len(result) > 20 {
		return nil, fmt.Errorf("would exceed 20 topics")
	}
	return slices.Sorted(maps.Keys(result)), nil
}

func Plan(c Config, repos []Repo, only string) ([]Row, error) {
	return evaluate(c, repos, only, true)
}

// GroupRows only classifies the current snapshot. Topic limits never block an audit.
func GroupRows(c Config, repos []Repo, only string) ([]Row, error) {
	return evaluate(c, repos, only, false)
}

func evaluate(c Config, repos []Repo, only string, plan bool) ([]Row, error) {
	var rows []Row
	for _, r := range repos {
		if (r.Visibility != "PUBLIC" && !c.IncludePrivate) || matches(c.Exclude, r.Name) ||
			(only != "" && !strings.EqualFold(only, r.Name)) {
			continue
		}
		r.Topics = slices.Sorted(slices.Values(r.Topics))
		row := Row{Repo: r, Desired: r.Topics}
		var rules []Group
		for _, g := range c.Groups {
			if g.matches(r) {
				row.Groups = append(row.Groups, g.Name)
				rules = append(rules, g)
			}
		}
		if plan && !r.Archived && !r.Fork {
			topics, err := desired(r.Topics, rules)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", r.Name, err)
			}
			row.Desired = topics
		}
		rows = append(rows, row)
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("no repositories in scope, check owner, token access and selectors")
	}
	slices.SortFunc(rows, func(a, b Row) int {
		if a.Pushed == b.Pushed {
			return strings.Compare(a.Name, b.Name)
		}
		return strings.Compare(b.Pushed, a.Pushed)
	})
	return rows, nil
}
