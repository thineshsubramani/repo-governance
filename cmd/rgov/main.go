package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/thineshsubramani/repo-governance/internal/github"
	"github.com/thineshsubramani/repo-governance/internal/policy"
	"github.com/thineshsubramani/repo-governance/internal/report"
)

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if err := run(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "rgov:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	if len(os.Args) < 2 || os.Args[1] == "--help" || os.Args[1] == "help" {
		fmt.Println("rgov validate | scan | plan | apply --confirm  [--config config.yaml] [--repo NAME] [--out out] [--public-only]")
		return nil
	}
	cmd := os.Args[1]
	flags := flag.NewFlagSet(cmd, flag.ContinueOnError)
	config := flags.String("config", "config.yaml", "YAML file")
	out := flags.String("out", "out", "scan output directory")
	only := flags.String("repo", "", "one repository name")
	public := flags.Bool("public-only", false, "force public repository scope")
	confirm := flags.Bool("confirm", false, "allow topic writes for apply")
	if err := flags.Parse(os.Args[2:]); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected arguments %v", flags.Args())
	}
	switch cmd {
	case "scan", "plan", "validate":
	case "apply":
		if !*confirm {
			return fmt.Errorf("review plan first, then use apply --confirm")
		}
	default:
		return fmt.Errorf("unknown command %q", cmd)
	}
	file, err := os.Open(*config)
	if err != nil {
		return err
	}
	defer file.Close()
	cfg, err := policy.Decode(file)
	if err != nil {
		return err
	}
	if cmd == "validate" {
		fmt.Println("configuration valid")
		return nil
	}
	if *public {
		cfg.IncludePrivate = false
	}
	token := os.Getenv("GITHUB_TOKEN")
	if token == "" {
		return fmt.Errorf("set GITHUB_TOKEN")
	}
	client := github.New(token)
	repos, err := client.Inventory(ctx, cfg)
	if err != nil {
		return err
	}
	evaluate := policy.Plan
	if cmd == "scan" {
		evaluate = policy.GroupRows
	}
	rows, err := evaluate(cfg, repos, *only)
	if err != nil {
		return err
	}
	fmt.Printf("%d repositories in scope\n", len(rows))
	if cmd == "scan" {
		return report.Write(*out, cfg, rows)
	}
	return topics(ctx, client, cfg, rows, cmd == "apply")
}

type topicWriter interface {
	ReplaceTopics(context.Context, string, policy.Row) error
}

func topics(ctx context.Context, client topicWriter, cfg policy.Config, rows []policy.Row, apply bool) error {
	var changes []policy.Row
	for _, row := range rows {
		if row.Changed() {
			fmt.Printf("%s %v: %v -> %v\n", row.Name, row.Groups, row.Topics, row.Desired)
			changes = append(changes, row)
		}
	}
	fmt.Printf("%d repositories with topic changes\n", len(changes))
	if !apply {
		return nil
	}
	if len(changes) > cfg.MaxChanges {
		return fmt.Errorf("exceeds max_changes=%d, scope with --repo", cfg.MaxChanges)
	}
	for i, row := range changes {
		if err := client.ReplaceTopics(ctx, cfg.Owner, row); err != nil {
			return fmt.Errorf("stopped at %s after %d verified writes: %w", row.Name, i, err)
		}
		fmt.Println("verified", row.Name)
	}
	return nil
}
