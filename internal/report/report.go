// Package report renders the same observed inventory in every format.
package report

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/thineshsubramani/repo-governance/internal/policy"
)

type record struct {
	Name       string `json:"repository"`
	Visibility string `json:"visibility"`
	Language   string `json:"language"`
	Branch     string `json:"branch"`
	Pushed     string `json:"pushed_at"`
	Issues     int    `json:"open_issues"`
	PRs        int    `json:"open_prs"`
	Archived   bool   `json:"archived"`
	Fork       bool   `json:"fork"`
	File       string `json:"workflow_file"`
	Workflow   string `json:"workflow_status"`
	Groups     string `json:"groups"`
	Topics     string `json:"topics"`
}

func flat(c policy.Config, rows []policy.Row) []record {
	records := make([]record, 0, len(rows))
	for _, r := range rows {
		records = append(records, record{c.Owner + "/" + r.Name, r.Visibility, r.Language, r.Branch, r.Pushed, r.Issues, r.PRs,
			r.Archived, r.Fork, c.Workflow, r.Workflow, strings.Join(r.Groups, ";"), strings.Join(r.Topics, ";")})
	}
	return records
}

func csvData(records []record) ([]byte, error) {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	if err := w.Write([]string{"repository", "visibility", "language", "branch", "pushed_at", "open_issues", "open_prs", "archived", "fork", "workflow_file", "workflow_status", "groups", "topics"}); err != nil {
		return nil, err
	}
	for _, r := range records {
		row := []string{r.Name, r.Visibility, r.Language, r.Branch, r.Pushed, strconv.Itoa(r.Issues), strconv.Itoa(r.PRs),
			strconv.FormatBool(r.Archived), strconv.FormatBool(r.Fork), r.File, r.Workflow, r.Groups, r.Topics}
		for i, value := range row {
			if s := strings.TrimSpace(value); s != "" && strings.ContainsAny(s[:1], "=+-@") {
				row[i] = "'" + value
			}
		}
		if err := w.Write(row); err != nil {
			return nil, err
		}
	}
	w.Flush()
	return buf.Bytes(), w.Error()
}

func markdown(c policy.Config, rows []policy.Row) []byte {
	var b bytes.Buffer
	counts := map[string]int{}
	missing, ungrouped, prs := 0, 0, 0
	for _, r := range rows {
		if r.Workflow == "missing" {
			missing++
		}
		if len(r.Groups) == 0 {
			ungrouped++
		}
		for _, group := range r.Groups {
			counts[group]++
		}
		prs += r.PRs
	}
	fmt.Fprintf(&b, "# %s · Repository audit\n\n", c.Owner)
	fmt.Fprintf(&b, "**%d repositories** · %d open PRs · %d missing `%s` · %d ungrouped\n\n", len(rows), prs, missing, c.Workflow, ungrouped)
	escape := strings.NewReplacer("|", "&#124;", "<", "&lt;", ">", "&gt;", "[", "&#91;", "]", "&#93;")
	for _, g := range c.Groups {
		fmt.Fprintf(&b, "- %s · %d\n", escape.Replace(g.Name), counts[g.Name])
	}
	fmt.Fprintf(&b, "\n## Inventory\n\nLatest push in UTC. Workflow checks file presence on the default branch.\n\n")
	fmt.Fprintln(&b, "| Repository | Groups | Language | Last push | Issues | PRs | Workflow | Topics |")
	fmt.Fprintln(&b, "|---|---|---|---|---:|---:|---|---|")
	for _, r := range rows {
		status := ""
		if r.Archived {
			status += " · archived"
		}
		if r.Fork {
			status += " · fork"
		}
		if r.Visibility != "PUBLIC" {
			status += " · " + strings.ToLower(r.Visibility)
		}
		fmt.Fprintf(&b, "| [%s](https://github.com/%s/%s)%s | %s | %s | %.10s | %d | %d | %s | %s |\n",
			r.Name, c.Owner, r.Name, status, escape.Replace(strings.Join(r.Groups, ", ")), escape.Replace(r.Language), r.Pushed, r.Issues, r.PRs, r.Workflow, strings.Join(r.Topics, ", "))
	}
	return b.Bytes()
}

func Write(dir string, c policy.Config, rows []policy.Row) error {
	for _, r := range rows {
		if !c.IncludePrivate && r.Visibility != "PUBLIC" {
			return fmt.Errorf("nonpublic row in public report")
		}
	}
	files := map[string][]byte{}
	if c.Exports.Markdown {
		files["README.md"] = markdown(c, rows)
	}
	if c.Exports.JSON || c.Exports.CSV {
		records := flat(c, rows)
		if c.Exports.JSON {
			data, err := json.MarshalIndent(records, "", "  ")
			if err != nil {
				return err
			}
			files["repos.json"] = append(data, '\n')
		}
		if c.Exports.CSV {
			data, err := csvData(records)
			if err != nil {
				return err
			}
			files["repos.csv"] = data
		}
	}
	if len(files) == 0 {
		return nil
	}
	if err := os.MkdirAll(dir, 0750); err != nil {
		return err
	}
	for name, data := range files {
		if err := writeAtomic(dir, name, data); err != nil {
			return err
		}
	}
	return nil
}

func writeAtomic(dir, name string, data []byte) error {
	f, err := os.CreateTemp(dir, ".rgov-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), filepath.Join(dir, name))
}
