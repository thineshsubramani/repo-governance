package report

import (
	"encoding/csv"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/thineshsubramani/repo-governance/internal/policy"
)

func TestReport(t *testing.T) {
	var c policy.Config
	c.Owner = "test"
	c.Workflow = "ci.yml"
	c.Exports.Markdown = true
	d := t.TempDir()
	rows := []policy.Row{{Repo: policy.Repo{Name: "api", Branch: "=abc", Visibility: "PUBLIC", Topics: []string{"actual"}}, Groups: []string{"tools, cli", "Go"}, Desired: []string{"planned"}}}
	if err := Write(d, c, rows); err != nil {
		t.Fatal(err)
	}
	files, err := os.ReadDir(d)
	if err != nil || len(files) != 1 || files[0].Name() != "README.md" {
		t.Fatal("unexpected export", files)
	}
	c.Exports.JSON = true
	c.Exports.CSV = true
	if err := Write(d, c, rows); err != nil {
		t.Fatal(err)
	}
	read := func(name string) string {
		data, err := os.ReadFile(filepath.Join(d, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	var jsonRows []map[string]any
	if err := json.Unmarshal([]byte(read("repos.json")), &jsonRows); err != nil || len(jsonRows) != 1 || jsonRows[0]["topics"] != "actual" || jsonRows[0]["groups"] != "tools, cli;Go" {
		t.Fatal(jsonRows, err)
	}
	csvRows, err := csv.NewReader(strings.NewReader(read("repos.csv"))).ReadAll()
	if err != nil || len(csvRows) != 2 || csvRows[1][3] != "'=abc" || csvRows[1][11] != "tools, cli;Go" {
		t.Fatal(csvRows, err)
	}
	if strings.Contains(read("README.md"), "planned") {
		t.Fatal("published uncommitted plan")
	}
	rows[0].Visibility = "PRIVATE"
	if err := Write(d, c, rows); err == nil {
		t.Fatal("private repository in public output")
	}
}
