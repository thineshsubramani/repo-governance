# repo-governance

`rgov` inventories one GitHub owner, groups repositories, generates reports and reconciles GitHub topics. It runs as a static Go binary or a Linux container. The only direct Go dependency is the YAML parser.

## Run on Linux

Use the repository root as the working directory. Set `GITHUB_TOKEN` in your shell or secret manager. If you're already logged in with the GitHub CLI, use `export GITHUB_TOKEN="$(gh auth token)"`.

```bash
docker build -t rgov:local .
mkdir -p out

run_governance() {
  docker run --rm --read-only --user "$(id -u):$(id -g)" \
    -e GITHUB_TOKEN \
    -v "$PWD/config.yaml:/config.yaml:ro" \
    -v "$PWD/out:/out" \
    "${RGOV_IMAGE:-rgov:local}" "$@"
}

run_governance validate
run_governance scan
run_governance plan --repo sheet-cli
```

On SELinux hosts use `:ro,Z` and `:Z` on dedicated bind mounts if required. The final scratch image contains the executable and CA roots. Supply your config at runtime. Running with the host UID lets the process write into your output directory.

For a native build with Go 1.26 or newer, run `go build -o rgov ./cmd/rgov` and substitute `./rgov` for `run_governance`.

| Command | Effect |
|---|---|
| `validate` | Check YAML locally without a token |
| `scan --out out` | Write the observed inventory to disk |
| `plan` | Print groups and before/after topics for affected repos |
| `apply --repo sheet-cli --confirm` | Recompute and apply the current rules to one repository |
| `apply --confirm` | Recompute and apply to all eligible repositories within the configured cap |

Use `--config FILE` to load another YAML file, `--repo NAME` to narrow the result and `--public-only` to override private discovery. An empty scope fails to prevent publishing a blank report.

## Change the rules

Edit [config.yaml](config.yaml). For private projects use a separate, ignored `personal.local.yaml` and a separate output directory. Never commit tokens or private group names.

```yaml
owner: thineshsubramani
include_private: false
exclude: [audit-reports, "test-*"]
workflow: hardening.yml
max_changes: 10
exports:
  markdown: true
  json: false
  csv: false
groups:
  - name: Go services
    repos: ["api-*", sheet-cli]
    languages: [Go]
    add: [golang, backend]
    remove: [legacy-backend]
  - name: Side projects
    repos: ["lab-*", sheet-cli]
```

- Repository globs and primary languages match case-insensitively. Any item in a list can match. When both lists exist, both must match. Exclusions win.
- Groups can overlap. A group without `add` or `remove` only classifies. All matching groups contribute to one desired topic set. Rename a topic by removing the old name and adding the new one.
- Unrelated topics survive. Forks and archives appear in reports but never get writes. Git release tags, labels and workflow files are untouched.
- A conflicting add/remove, more than 20 resulting topics, or an exceeded repository cap stops apply before writes. Use `--repo` on both plan and apply for a small rollout.
- Apply computes a fresh plan. Each change checks current topics again, replaces the full set and verifies GitHub's response. The read and replacement are separate requests. Avoid concurrent writers. On failure earlier successes remain. Re-run plan before retrying.

## Reports

| File | Default | Contents |
|---|---|---|
| `out/README.md` | On | Group counts and inventory sorted by latest push |
| `out/repos.json` | Off | Flat array with one object per repository |
| `out/repos.csv` | Off | Same fields with a header and one row per repository |

Set `exports.json` or `exports.csv` to true independently. Groups and topics are semicolon-delimited strings. Formula-like CSV cells receive a leading apostrophe. Workflow status checks file presence on the default branch. It does not indicate whether CI passed. Reports use actual topics, never pending changes. Disabled formats leave existing files on disk, so use fresh output directories for different scopes.

## GitHub Actions

| Workflow | Trigger | Result |
|---|---|---|
| [Go container CI](.github/workflows/hardening.yml) | PR, main, version tag, manual | Vet, race tests, config validation and container smoke test |
| [Public repository audit](.github/workflows/audit.yml) | Daily 02:17 UTC / 10:17 MYT or manual | Build locally, run scan with public scope, upload enabled files as an artifact |
| [Publish Docker Hub](.github/workflows/dockerhub.yml) | Manual from main or a vMAJOR.MINOR.PATCH tag | Test and publish Linux amd64 and arm64 |

The audit publishes only changed Markdown to the owner's `audit-reports` repository when `AUDIT_REPORT_TOKEN` is set. Without it, download the artifact from the run. The public workflow forces public visibility even when the YAML enables private repositories. No workflow runs apply.

Configure **Settings → Secrets and variables → Actions**.

| Name | Kind | Use |
|---|---|---|
| `REPO_TOKEN` | Secret | Read access to the target inventory, contents, issues and PRs. The audit falls back to the workflow token if absent. Verify coverage because tokens can see different repositories. |
| `AUDIT_REPORT_TOKEN` | Optional secret | Contents write on the dedicated audit-reports repository |
| `DOCKERHUB_USERNAME` | Variable or secret | Docker Hub username and image namespace |
| `DOCKERHUB_TOKEN` | Secret | Docker Hub access token with push permission |

For local topic apply use a separate token with repository administration write access for only the target repositories. See [GitHub topics](https://docs.github.com/en/rest/repos/repos#replace-all-repository-topics) and [Docker Hub tokens](https://docs.docker.com/security/access-tokens/).

After the first successful publish, reuse the shell function above with a pulled image.

```bash
export RGOV_IMAGE="${DOCKERHUB_USERNAME}/repo-governance:latest"
docker pull "$RGOV_IMAGE"
run_governance scan
```

Publish runs also push `sha-<full commit SHA>` and either `main` or the release tag. Pin a SHA tag or digest for scheduled jobs.

## Where to make changes

| Path | Responsibility |
|---|---|
| [cmd/rgov](cmd/rgov) | Flags, command flow and change budget |
| [internal/github](internal/github) | HTTP, GraphQL pages, topic reads and writes |
| [internal/policy](internal/policy) | Strict configuration, selection, groups and desired state. No I/O during evaluation. |
| [internal/report](internal/report) | Markdown, JSON, CSV and atomic file replacement |

Discovery reads 50 repositories per GraphQL page. All grouping runs in memory. For N repositories and G bounded rules, evaluation costs O(N × G + N log N) including sorting. Memory is O(N) for fixed group counts and metadata sizes. Applying K changes adds two REST calls per changed repository. API errors stop the run.

```bash
go vet ./...
go test -race ./...
docker build --target test .
```

The Go CLI replaces the Python audit runner. Existing standalone Semgrep and Grafana echo workflows are independent. The earlier Python source remains available in Git history.
