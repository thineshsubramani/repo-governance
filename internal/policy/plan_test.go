package policy

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

const config = `owner: test
workflow: ci.yml
max_changes: 3
exclude: [temp*]
groups:
  - name: Infra
    repos: [api*]
    add: [infra]
    remove: [old]
  - name: Go
    languages: [Go]
    repos: [api*]
    add: [go, infra]
`

func TestPlan(t *testing.T) {
	c, err := Decode(strings.NewReader(config))
	if err != nil {
		t.Fatal(err)
	}
	repos := []Repo{
		{Name: "api", Language: "go", Visibility: "PUBLIC", Topics: []string{"old", "custom"}},
		{Name: "api-private", Visibility: "PRIVATE"},
		{Name: "api-fork", Visibility: "PUBLIC", Fork: true},
		{Name: "api-archived", Visibility: "PUBLIC", Archived: true},
		{Name: "temp", Visibility: "PUBLIC"},
		{Name: "other", Language: "Go", Visibility: "PUBLIC"},
	}
	rows, err := Plan(c, repos, "")
	if err != nil || len(rows) != 4 {
		t.Fatal(rows, err)
	}
	if !slices.Equal(rows[0].Groups, []string{"Infra", "Go"}) || !slices.Equal(rows[0].Desired, []string{"custom", "go", "infra"}) {
		t.Fatal(rows[0])
	}
	for _, r := range rows[1:] {
		if r.Changed() {
			t.Fatal("unexpected write", r)
		}
	}
	repos[0].Topics = rows[0].Desired
	rows, err = Plan(c, repos, "API")
	if err != nil || len(rows) != 1 || rows[0].Changed() {
		t.Fatal("not idempotent", rows, err)
	}
	c.IncludePrivate = true
	if _, err := Plan(c, repos, "api-private"); err != nil {
		t.Fatal(err)
	}
	c.Groups[1].Remove = []string{"infra"}
	if _, err := Plan(c, repos, ""); err == nil {
		t.Fatal("accepted conflicting changes")
	}
}

func TestInvalid(t *testing.T) {
	for _, extra := range []string{"typo: true", "---\nowner: someone", "  - name: Empty", "    remove: [go]", "    remove: [BAD]", "  - name: Invalid\n    repos: ['[']"} {
		if _, err := Decode(strings.NewReader(config + extra)); err == nil {
			t.Error("accepted", extra)
		}
	}
	var topics []string
	for i := range 21 {
		topics = append(topics, fmt.Sprint(i))
	}
	if _, err := desired(topics, nil); err == nil {
		t.Error("accepted 21 topics")
	}
}
