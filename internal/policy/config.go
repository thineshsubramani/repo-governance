// Package policy turns repository snapshots into groups and topic changes.
// It has no GitHub client or filesystem dependencies.
package policy

import (
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"
)

type Config struct {
	Owner          string
	IncludePrivate bool `yaml:"include_private"`
	Exclude        []string
	Workflow       string
	MaxChanges     int `yaml:"max_changes"`
	Exports        struct{ Markdown, JSON, CSV bool }
	Groups         []Group
}

type Group struct {
	Name                          string
	Repos, Languages, Add, Remove []string
}

var (
	ownerName    = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9-]{0,38}$`)
	workflowName = regexp.MustCompile(`^[a-zA-Z0-9_.-]+\.ya?ml$`)
	topicName    = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,49}$`)
)

func Decode(r io.Reader) (Config, error) {
	var c Config
	dec := yaml.NewDecoder(r)
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil {
		return c, err
	}
	if dec.Decode(new(any)) != io.EOF {
		return c, errors.New("expected one YAML document")
	}
	if !ownerName.MatchString(c.Owner) || !workflowName.MatchString(c.Workflow) || c.MaxChanges < 1 {
		return c, errors.New("set owner, workflow filename and positive max_changes")
	}
	names := map[string]bool{}
	patterns := append([]string{}, c.Exclude...)
	for _, g := range c.Groups {
		name := strings.ToLower(strings.TrimSpace(g.Name))
		if name == "" || names[name] || strings.ContainsAny(g.Name, "|\n\r;") || len(g.Repos)+len(g.Languages) == 0 {
			return c, fmt.Errorf("group %q needs a unique name and a selector", g.Name)
		}
		names[name] = true
		patterns = append(patterns, g.Repos...)
		for _, lang := range g.Languages {
			if strings.TrimSpace(lang) == "" {
				return c, fmt.Errorf("empty language in %s", g.Name)
			}
		}
		for _, topics := range [][]string{g.Add, g.Remove} {
			for _, t := range topics {
				if !topicName.MatchString(t) {
					return c, fmt.Errorf("invalid topic %q", t)
				}
			}
		}
		if _, err := desired(nil, []Group{g}); err != nil {
			return c, err
		}
	}
	for _, p := range patterns {
		if _, err := path.Match(p, ""); err != nil || p == "" || strings.Contains(p, "/") {
			return c, fmt.Errorf("invalid repository glob %q", p)
		}
	}
	return c, nil
}
