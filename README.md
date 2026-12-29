# Satusky CLI (1ctl)

A command-line tool for managing containerized applications with Satusky Cloud Platform.

## Installation

### Homebrew (macOS/Linux)

```bash
brew install --cask SatuSkyCloud/tap/satuctl
```

Upgrade:

```bash
brew upgrade --cask SatuSkyCloud/tap/satuctl
```

The Homebrew package is named `satuctl`; the command it installs is `1ctl`
(also linked as `satuctl`). All examples in this README use `1ctl`.

If macOS says *"1ctl" Not Opened. Apple could not verify "1ctl" is free of
malware* (releases up to v0.16.0 are not notarized), clear the quarantine flag
Homebrew set on the download:

```bash
xattr -dr com.apple.quarantine "$(brew --caskroom)/satuctl"
```

### Shell script (Linux/macOS)

```bash
curl -fsSL https://raw.githubusercontent.com/SatuSkyCloud/1ctl/main/install.sh | bash
```

To upgrade a shell-script installation, rerun the same command. The installer
downloads the latest **published release**, verifies its SHA-256 checksum and
replaces `/usr/local/bin/1ctl`. It does not install unreleased PR code or change
your saved profiles. Updates are manual, not automatic.

```bash
type -a 1ctl
/usr/local/bin/1ctl --version
```

Use one installation method: an existing Homebrew binary in `/opt/homebrew/bin`
may take precedence over the shell installation. Check `type -a 1ctl` if the
version appears unchanged. The shell installer is not a replacement for macOS
Developer ID signing/notarization; do not disable Gatekeeper to install 1ctl.

### Managed Convex

With an authenticated profile and organization selected:

```bash
1ctl convex create --name my-convex --size 10Gi
1ctl convex list
1ctl convex status <id-or-name>
1ctl convex connection <id-or-name>
1ctl convex get <id-or-name>
1ctl convex redeploy <id-or-name>
1ctl convex credentials <id-or-name> # Explicitly reveals the sensitive instance secret
1ctl --output json convex delete <id-or-name> --yes
```

Convex uses platform-managed, instance-isolated Spaces credentials; no S3 keys
are needed on the command line. `--dashboard=false` disables its dashboard.
Creation/redeploy are asynchronous: acceptance is not readiness. `status`
observes Kubernetes readiness, **not public DNS/HTTPS reachability**; this command
group does not yet offer `--wait`. `connection` returns backend-provided URLs
without exposing the instance secret. General get/list output omits credential
annotations, including for legacy instances.

Deletion tears down service resources and may remove its database volume;
Spaces bucket data is retained, and the instance IAM credentials are revoked.
Back up before deletion. JSON deletion requires `--yes`. Redeploy preserves the
existing instance's package pin and credentials; it is not a version upgrade.

### Windows

Download from [Releases](https://github.com/SatuSkyCloud/1ctl/releases/latest), extract, and add to PATH.

### Build from source

#### Local development build

A standard build connects to `api.satusky.com` by default:

```bash
git clone https://github.com/satuskycloud/1ctl.git
cd 1ctl
go build -o 1ctl ./cmd/1ctl
```

To point the binary at a local API server, override the default URLs at compile time via ldflags:

```bash
go build \
  -ldflags "-X '1ctl/internal/config.defaultAPIURL=http://localhost:8080/v1/cli' \
            -X '1ctl/internal/config.defaultDockerUploadURL=http://localhost:3000'" \
  -o 1ctl ./cmd/1ctl
```

Alternatively, override at runtime with environment variables (no rebuild needed):

```bash
export SATUSKY_API_URL=http://localhost:8080/v1/cli
export SATUSKY_DOCKER_API_URL=http://localhost:3000
./1ctl deploy ...
```

#### Production build (CI/CD)

Production releases are built by GoReleaser. Merges to `main` automatically read the top `RELEASE_NOTES.md` version, create the matching semver tag, and publish the release. Pull request CI runs Linux tests, linting, security scanning, and one Linux amd64 sanity build; the tag-triggered release pipeline owns the full cross-platform binary matrix.

Manual/emergency releases can still be triggered by pushing a semver tag:

```bash
git tag v0.X.Y && git push origin v0.X.Y
```

Do **not** run GoReleaser locally for production releases — the pipeline requires `HOMEBREW_TAP_TOKEN` and other CI secrets.

## Usage on GitHub Actions

```yaml
steps:
  - uses: actions/checkout@v4

  - uses: SatuSkyCloud/setup-1ctl@v1

  - name: Deploy app
    env:
      SATUSKY_API_KEY: ${{ secrets.SATUSKY_API_KEY }}
    run: |
      1ctl auth login
      1ctl deploy --cpu 100m --memory 256Mi \
        --env DATABASE_URL=${{ secrets.DATABASE_URL }}
```

## Quick Start

1. Get your API token from the SatuSky Control Panel at `https://cloud.satusky.com/<org-id>/token`

2. Authenticate:

```bash
1ctl auth login --token=your_api_token

# or using environment variable
export SATUSKY_API_KEY=your_api_token
1ctl auth login

# check authentication status (includes org info)
1ctl auth status

# logout
1ctl auth logout
```

3. Run the interactive wizard (new in v0.8.0):

```bash
# Detects your project runtime, suggests defaults, writes satusky.toml
cd your-project
1ctl launch

# Or skip the wizard and write satusky.toml yourself, then:
1ctl deploy
```

> **Memory unit suffix is required** as of v0.8.0: use `--memory 512Mi`, never `--memory 512`. Bare numbers are parsed by Kubernetes as bytes and silently OOMKill the pod.

## 1ctl chat

`1ctl chat` is an interactive developer copilot for SatuSky Cloud, powered by your choice of OpenAI, Claude or DeepSeek. One interface, three capabilities:

- **Advisor** — ask questions and get SatuSky best practices ("what's the difference between env and secret?", "what memory limit should my API have?")
- **Operator** — provision managed Postgres/Valkey/NATS, add domains, set env/secrets, deploy and diagnose — by driving the real `1ctl` binary (read-only commands run freely; mutating actions show a preview and ask for confirmation)
- **Builder** — "create my react application": the agent asks clarifying questions, writes files, runs install/build, and can deploy the result

### Quick start

```bash
# First run: pick a provider, paste your API key (input hidden), and the
# connection is tested with a real message before "Connected ✓"
1ctl chat

# Reconnect or switch providers from inside the chat
/connect claude
/switch deepseek

# One-shot mode: ask without starting the REPL
1ctl chat "how do I do a zero-downtime deploy?"
```

API keys can also come from environment variables — they take priority over stored keys and are never persisted:

```bash
export OPENAI_API_KEY=sk-...   # or ANTHROPIC_API_KEY, DEEPSEEK_API_KEY
1ctl chat
```

`1ctl auth login` is required for SatuSky actions (provisioning, domains, deploys); questions and file work work without it.

### Slash commands

| Command | What it does |
| --- | --- |
| `/connect [provider]` | Connect or reconnect a provider (openai, claude, deepseek) |
| `/switch <provider>` | Switch the active provider (auto-tests if never verified) |
| `/disconnect [provider]` | Remove a provider's API key (default: active provider) |
| `/providers` | Show providers, models and connection status |
| `/model [name]` | Show the active model, or set a new one |
| `/status` | Refresh and show the SatuSky state snapshot (profile, apps, databases, domains, credits) |
| `/tools on\|off` | Toggle workspace tools (files, shell, SatuSky) — default on |
| `/ask` · `/go` | Force question-first mode · skip questions and act |
| `/skill [path]` | Show the loaded skill, or load an alternate SKILL.md |
| `/export [path]` | Save the conversation transcript as markdown |
| `/clear` | Reset the conversation (keeps the connection) |
| `/help` | List all commands |
| `/exit` | Leave the chat (Ctrl-C / Ctrl-D work too) |

### Security

API keys are stored in `~/.satusky/chat.json` (mode 0600), never logged, and never printed back after connect — key input is hidden while pasting (`--show-key` echoes it while you type, for verification). Environment variables (`OPENAI_API_KEY`, `ANTHROPIC_API_KEY`, `DEEPSEEK_API_KEY`) take priority over stored keys and are never written to disk.

## Usage Examples

### Deployments

```bash
# Basic deployment
1ctl deploy --cpu-request 250m --cpu-limit 1 --memory 512Mi

# Deploy to managed cloud, targeting a specific zone
1ctl deploy --cpu-request 250m --cpu-limit 1 --memory 1Gi --zone my-kul-1b

# Deploy with a custom domain (Let's Encrypt picked automatically for non-*.satusky.com hosts)
1ctl deploy --cpu-request 250m --cpu-limit 1 --memory 1Gi --domain example.com

# BYOA: deploy to one of YOUR machines, by name
1ctl deploy --cpu-request 250m --cpu-limit 1 --memory 1Gi --machine my-machine-1

# BYOA: deploy to all your machines labelled satusky.com/production
1ctl deploy --cpu-request 250m --cpu-limit 1 --memory 1Gi --machine-tag production

# Deploy a pre-built image (skips local Docker build and push)
1ctl deploy --cpu-request 250m --cpu-limit 1 --memory 512Mi --image registry.satusky.com/satusky-container-registry/myapp:abc1234

# Deploy with rolling update strategy (default: 25% max surge, 25% max unavailable)
1ctl deploy --cpu-request 250m --cpu-limit 1 --memory 1Gi --strategy rolling --rolling-max-surge 1 --rolling-max-unavailable 0

# Deploy with recreate strategy (stops all pods before starting new ones)
1ctl deploy --cpu-request 250m --cpu-limit 1 --memory 1Gi --strategy recreate

# Reserved: --wait-for currently fails before build because the atomic backend
# cannot persist or reconcile dependency-readiness declarations safely.

# Block until pods are Running (5min default timeout)
1ctl deploy --cpu-request 250m --cpu-limit 1 --memory 1Gi --wait

# JSON output (global flag — works on deploy, env, secret, machine, token, ingress, service,
# credits, audit, notifications, pricing, cluster, domains, postgres, valkey, volumes)
1ctl --output json deploy list | jq '.[] | select(.status == "Running")'

# List deployments (NAME column shows the app label as of v0.8.0)
1ctl deploy list

# Get deployment info
1ctl deploy get --deployment-id=123

# Check deployment status
1ctl deploy status --deployment-id=123 --watch

# Open the deployed app URL in your browser
1ctl deploy open --deployment-id=123

# Scale an existing deployment without rebuilding
1ctl deploy scale --deployment-id=123 --replicas 4

# Roll back to the previous release
1ctl deploy rollback --deployment-id=123

# Rolling restart (pick up new env / config without redeploying the image)
1ctl deploy restart --deployment-id=123

# Tear down a deployment (prompts for confirmation; use --yes to skip)
1ctl deploy delete --deployment-id=123 --yes
```

> **Default targeting is managed cloud.** Even if you have registered machines, `1ctl deploy` (with no `--machine*` flag) goes to the marketplace. To use your own hardware pass `--machine` or `--machine-tag` explicitly. This changed in v0.8.0.

#### Build arguments and secrets

Pass values to the Dockerfile's `ARG` instructions with `--build-arg`, and tokens or passwords the build needs with `--build-secret`. Both can be repeated:

```bash
# NAME=value, or NAME alone to take the value from the environment
1ctl deploy --build-arg APP_VERSION=1.4.0 --build-arg GIT_SHA

# Read the secret from an environment variable or from a file
1ctl deploy --build-secret id=npm_token,env=NPM_TOKEN
1ctl deploy --build-secret id=npmrc,src=../secrets/npmrc
```

Or keep them in `satusky.toml`:

```toml
[build.args]
APP_VERSION = "1.4.0"

[build.secrets]
npm_token = { env = "NPM_TOKEN" }
npmrc = { file = "../secrets/npmrc" }
```

A flag overrides the same name in the file. The Dockerfile reads them like this:

```dockerfile
ARG APP_VERSION
RUN --mount=type=secret,id=npm_token \
    NPM_TOKEN="$(cat /run/secrets/npm_token)" npm ci
```

- Build arguments can be read from the finished image. Never use them for secrets.
- A secret's value cannot be written on the command line or in `satusky.toml`. A secret is only available to the `RUN` steps that mount it.
- A relative path starts at the directory you run `1ctl` from. If a secret file is inside the project, list it in `.dockerignore`, or it is uploaded with the source code too.
- Limits: 100 arguments and 20 secrets, 64 KiB for each value, and 256 KiB in total.
- The flags are refused with a pre-built image (`--image`), because nothing is built.

#### Container user

SatuSky never runs a container as root. If the image has no `USER`, or has `USER root` or a named user such as `USER node`, SatuSky runs it as uid 1000. An image with a numeric `USER` runs as that uid. To pick the uid yourself, set `run_as_user` under `[app]` in `satusky.toml`.

The app can write to its own volumes: SatuSky gives the volume's files the group the app runs as. An app deployed before this existed gets it at its next deploy, and `1ctl deploy` says so. Some programs refuse to start when their files are writable by a group, for example Postgres (data directory) and OpenSSH (keys). For those, leave the volume alone, or name the group yourself:

```toml
[app]
volume_group = "off"   # or a group id, for example 1000
```

`1ctl volumes inspect` shows the group and whether the volume is writable.

Known limit: if you switch to an image that runs as another uid, files the old user made with mode 0644 stay read-only for the new one. Set `run_as_user` to the old uid, or have the app write its files group-writable (umask 0002) before you switch.

In a multi-stage build, `COPY --from=build` copies files owned by root, so an app running as uid 1000 cannot write to them (for example Next.js writing `/app/.next`). Copy them with the owner the app runs as:

```dockerfile
FROM node:20-alpine AS build
WORKDIR /app
COPY . .
RUN npm ci && npm run build

FROM node:20-alpine
WORKDIR /app
COPY --from=build --chown=1000:1000 /app /app
USER 1000
CMD ["npm", "start"]
```

If the app crashes with a permission error, `1ctl app events` says so and points to this fix.

### Managed Valkey

```bash
# Private standalone cache with persistence, AOF, and metrics
1ctl valkey create sessions

# Pin to a specific eligible machine instead of automatic placement
1ctl valkey create sessions-local --machine-id 89905f5f769867452a7bd6c7505ab34d

# Primary plus two read replicas (replicas do not provide automatic failover)
1ctl valkey create shared-cache --topology replicated --instances 3 --storage-size 16Gi

1ctl valkey status sessions
1ctl valkey credentials sessions
```

When `--machine-id` is omitted, the platform selects an eligible live machine,
persists that placement, and reuses it during reconciliation. Managed Valkey
uses private ClusterIP endpoints. See the
[managed Valkey guide](examples/user-journeys/13-managed-valkey.md) for safe
updates, ACL users, credential rotation, metrics, logs, and current limitations.

### High Availability (PDB, HPA, VPA)

```bash
# Deploy with HPA auto-scaling
1ctl deploy --cpu 2 --memory 1Gi --hpa --hpa-max-replicas 5

# Deploy with VPA recommendations (read-only mode)
1ctl deploy --cpu 2 --memory 1Gi --vpa --vpa-mode Off

# Deploy with VPA resource bounds
1ctl deploy --cpu 2 --memory 1Gi --vpa --vpa-mode Initial \
  --vpa-min-cpu 100m --vpa-max-cpu 4 \
  --vpa-min-memory 128Mi --vpa-max-memory 8Gi

# Deploy with PDB for disruption protection
1ctl deploy --cpu 2 --memory 1Gi --replicas 3 --pdb --pdb-type percent --pdb-percent 60

# Deploy with fixed PDB minimum
1ctl deploy --cpu 2 --memory 1Gi --replicas 3 --pdb --pdb-type fixed --pdb-min-available 2

# Combined: HPA + VPA in Off mode (scaling + recommendations)
1ctl deploy --cpu 2 --memory 1Gi --hpa --hpa-cpu-target 70 --vpa --vpa-mode Off

# Manual replica count
1ctl deploy --cpu 2 --memory 1Gi --replicas 3
```

**Note:** PDB auto-enables when replicas > 1. HPA and VPA with mode `Auto` cannot be used together.

<!-- The `1ctl service` command was hidden from `--help` in v0.8.0.
     Kubernetes Services are now a `deploy` implementation detail; the
     `deploy` orchestrator creates and updates the Service automatically.
     The command is still callable for scripts that depend on it. -->


### Secrets

```bash
# Create a secret
1ctl secret create --deployment-id=123 --name=mysecret --env="KEY1=value1" --env="KEY2=value2" --project=test-genesis-org

# List secrets
1ctl secret list
```

### Environment Variables

```bash
# Create or merge env vars (upsert — keys you don't pass are preserved)
1ctl env create --deployment-id=123 --env="DB_HOST=localhost" --env="DB_PORT=5432"

# List environments
1ctl env list
1ctl env list --deployment-id=123

# Remove a single key
1ctl env unset --deployment-id=123 --key=DB_HOST
```

> The wholesale `env delete` was removed in development; use `env unset --key=<name>` for per-key removal. Same change applies to `secret`.

### Custom Domains

```bash
# Attach a custom domain to an app (resolves deployment/service/namespace internally)
1ctl domains add app.example.com --app myapp

# *.satusky.com hostnames use the platform-managed wildcard cert
1ctl domains add foo.satusky.com --app myapp

# List domains in the current organization
1ctl domains list

# Show DNS / TLS status for a domain
1ctl domains check app.example.com

# Detach a domain (refuses cross-app removal even when the domain matches)
1ctl domains delete app.example.com --app myapp --yes
```

> **TLS is automatic for custom domains.** Use `1ctl deploy status` or `1ctl domains check` to verify certificate readiness.

### Organizations (Multi-Tenant)

```bash
# List all organizations
1ctl org list

# View current organization
1ctl org current

# Switch to a different organization (for multi-org users)
1ctl org switch --org-id=<organization-uuid>
1ctl org switch --org-name=my-org

# Create a new organization
1ctl org create --name "My Organization" --description "Description"

# Delete an organization
1ctl org delete <org-id>

# Team management
1ctl org team list
1ctl org team add --email user@example.com --role member
1ctl org team role <org-user-id> --role admin
1ctl org team delete <org-user-id>
```

### Credits & Billing

```bash
# View credit balance
1ctl credits balance

# View transaction history
1ctl credits transactions --limit 10

# View machine usage
1ctl credits usage --days 7

```

> Top-up, invoices, auto-topup, and billing notifications were moved from the CLI to the SatuSky Control Panel (web UI). The CLI keeps read-only visibility (`balance` / `transactions` / `usage`).

### Managed Postgres

`1ctl postgres` manages CNPG-backed Postgres clusters exposed by the SatuSky backend storage API.

```bash
# See available Kubernetes storage classes
1ctl postgres storage-classes

# Create a managed Postgres cluster
1ctl postgres create app-db \
  --database app \
  --user app \
  --storage-class local-path \
  --storage-size 10Gi

# List, inspect, and watch readiness
1ctl postgres list
1ctl postgres get <storage-id>
1ctl postgres status <storage-id>

# Retrieve credentials or connect with psql
1ctl postgres credentials <storage-id>
1ctl postgres connect <storage-id>

# Forward a local port to the cluster service
1ctl postgres proxy <storage-id> --local-port 15432

# List database users
1ctl postgres users list <storage-id>

# Manage external access rules
1ctl postgres firewall list <storage-id>
1ctl postgres firewall add <storage-id> --cidr 203.0.113.10/32 --description "office"
1ctl postgres firewall disable <storage-id> <rule-id>

# Show and enable extensions such as vector
1ctl postgres extensions list <storage-id>
1ctl postgres extensions enable <storage-id> vector --database app

# Re-apply resources or destroy the cluster
1ctl postgres redeploy <storage-id>
1ctl postgres delete <storage-id> --yes
```

### Builds

`1ctl deploy` prints a build ID as soon as the image build is queued. Use it from another
terminal, also before the app exists. A build is visible only to the user and organization
that started it.

```bash
# Your newest builds, or only those of one app
1ctl builds list
1ctl builds list --app <name> --limit 5

# State, image and error of a build
1ctl builds status <build-id>

# Build log so far, or follow it until the build ends (exits non-zero if it fails)
1ctl builds logs <build-id>
1ctl builds logs <build-id> --follow
```

### Logs

```bash
# View deployment logs
1ctl logs --deployment-id <deployment-id>

# Stream logs in real-time
1ctl logs --deployment-id <deployment-id> --follow

# View log statistics
1ctl logs --deployment-id <deployment-id> --stats

# Limit number of lines
1ctl logs --deployment-id <deployment-id> --tail 50
```

### Notifications

```bash
# List notifications
1ctl notifications list
1ctl notifications list --unread --limit 10

# Get unread count
1ctl notifications count

# Mark notifications as read
1ctl notifications read --id <notification-id>
1ctl notifications read --all

# Delete a notification
1ctl notifications delete --id <notification-id>
```

### Marketplace

```bash
# Browse marketplace apps
1ctl marketplace list
1ctl marketplace list --limit 10 --sort popularity

# Get app details (accepts the app name or its marketplace ID)
1ctl marketplace get paperless

# Deploy a marketplace app (app name first, optional deployment name second)
1ctl marketplace deploy paperless my-paperless \
  --hostname my-machine --cpu 2 --memory 4Gi \
  --storage-size 20Gi
```

`1ctl marketplace list` reports one of three statuses:

| Status | Meaning |
| --- | --- |
| `Available` | A trusted package release is pinned. `marketplace deploy` will work. |
| `Coming Soon` | No release is pinned yet, but the app is planned. |
| `Unavailable` | No release is pinned and an `Availability code` explains why. |

An app only becomes `Available` once a signed, certified package release is
registered and pinned to its catalog row. If an app you need shows `Coming Soon`
or `Unavailable`, that pin is what is missing.

### Marketplace package authoring (maintainers)

Authoring, signing, certifying, and registering marketplace packages is operator
workflow that runs from the **`satusky-core_backend`** repository — it needs
database credentials and the operator signing key, so it is not something a CLI
user runs. See `configs/marketplace/README.md` in that repository for the full
runbook, including package layout, digest-pinning, and troubleshooting.

### User Profile

```bash
# View current user profile
1ctl user me

# Update profile
1ctl user update --name "New Name" --email "new@email.com"

# Change password (interactive)
1ctl user password

# View permissions
1ctl user permissions

# Revoke all sessions
1ctl user sessions revoke
```

### API Tokens

```bash
# List API tokens
1ctl token list

# Create a new token
1ctl token create --name "CI/CD Token" --expires 90

# Get token details
1ctl token get <token-id>

# Enable/disable a token
1ctl token enable <token-id>
1ctl token disable <token-id>

# Delete a token
1ctl token delete <token-id>
```

### Audit Logs

```bash
# List audit logs
1ctl audit list
1ctl audit list --limit 20 --action create --user <user-id>

# Get audit log details
1ctl audit get <log-id>
```

> Audit export was moved to the SatuSky Control Panel (web UI). The CLI keeps list + get.

<!-- `1ctl talos` and `1ctl admin` were removed in the v0.7.x cleanup
     commit (f07d3f8). They were operator-facing surfaces moved to
     dedicated internal tooling. The README sections are kept out of
     this user-facing doc so the public command list stays accurate. -->

### Machines

```bash
# List machines
1ctl machine list

# Get machine info
1ctl machine info --machine-name=my-machine
```

### Shell Completion

Auto-complete commands, flags, and app names with TAB — works across zsh, bash, fish, and PowerShell:

```bash
# One command to install — auto-detects your shell
1ctl completion install
```

This installs a script to the right location for your shell and prints the one config line to add to your `~/.zshrc` / `~/.bashrc`. Completions auto-update when `1ctl` changes — no re-install needed.

Manual generation (if you prefer):
```bash
# Zsh (recommended: fpath, lazy-loaded)
1ctl completion zsh > ~/.zsh/completions/_1ctl
echo 'fpath=(~/.zsh/completions $fpath)' >> ~/.zshrc
rm -f ~/.zcompdump && compinit

# Bash
1ctl completion bash > ~/.bash_completion.d/1ctl
echo 'source ~/.bash_completion.d/1ctl' >> ~/.bashrc

# Fish (auto-loaded from ~/.config/fish/completions/)
1ctl completion fish > ~/.config/fish/completions/1ctl.fish

# PowerShell
1ctl completion powershell >> $PROFILE
```

### Help & Version

```bash
# Get help
1ctl --help
1ctl deploy --help

# View version
1ctl --version
```

## Contributing guide

See [CONTRIBUTING.md](CONTRIBUTING.md)
