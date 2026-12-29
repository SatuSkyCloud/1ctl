# CLAUDE.md

`1ctl`, the command-line tool of the SatuSky cloud platform, in Go. This file
holds only what the code, the linters and the tests do not tell you. Task targets
are listed by `task --list-all`.

This repository is public. Code, comments, tests, commit messages and pull
requests must not name customers, machines, IP addresses, internal hostnames or
incidents, or describe how the private backend works. Use names such as `my-app`
and `example.com` in fixtures and help text.

## Commands

| Goal | Command |
| --- | --- |
| Fast check of what you changed | `./scripts/check.sh` |
| One test | `go test ./internal/api -run TestMyFunction -v` |
| All tests | `task test` |
| After changing a command, a flag or an API type | `task contract:generate`, commit `contracts/` |
| Run your build | `go run ./cmd/1ctl --help` |

`scripts/check.sh` also runs from a Stop hook (`.claude/hooks/on-stop.sh`). If a
check is wrong or needs something you cannot reach, say so instead of working
around it.

## Merging to main is a release

1. A push to `main` runs the CI workflow (`ci.yaml`).
2. When it passes, `auto-release.yml` reads the first `## Version` line in
   `RELEASE_NOTES.md` and tags that commit. You do not push tags yourself, even
   though `CONTRIBUTING.md` still describes that.
3. The tag starts `release.yml`, which publishes the GitHub release, the binaries
   and the Homebrew cask. Users get it at once.

So a pull request to `main` needs a new version at the top of `RELEASE_NOTES.md`.
Without one, nothing is released and `auto-release.yml` fails, because the tag
already points to an older commit. If `main` moves while CI runs, the older commit
is not tagged. The notes are for users: say what they can do now.

`auto-release.yml` starts after the workflow named `CI`, and `release.yml` looks up
`ci.yaml` by file name. Renaming either one stops releases.

## Generated and vendored contracts

- `contracts/cli.json` and `contracts/api-types.ts` are generated from the command
  tree and the types in `internal/api`. Do not edit them; CI rejects stale files.
- `contracts/backend-client-endpoints.json` is a pinned copy from the backend.
  Change it only together with its `.provenance` file.

## Tests must not reach a real backend

Without a profile or `SATUSKY_API_URL`, the client talks to production with the
login in `~/.satusky`. A test that forgets to set up its own server can therefore
act on real apps.

- Point `SATUSKY_API_URL` at an `httptest` server, and use
  `helpers.SetupTestContext` or `context.NewTestStore` for the login.
- `scripts/check.sh` runs tests with an empty home folder and a dead proxy, so a
  forgotten test fails there. A plain `go test` has no such protection.
- `task test:integration` is not part of CI and needs a login. Do not run it, or
  any command that changes something, unless the user asks for it.

## Rules and why

- Scripts read the output of `--output json`. Print lists with
  `utils.PrintListOrJSON`, so an empty list is `[]` and not `null`. Do not rename or
  remove a JSON field, a flag or a command without a deprecation in the notes.
- Never print or log a token, a secret value or an authorization header. This
  includes JSON output, `--help` defaults and error text.
- CI runs `gosec` with no exceptions file, so a finding in new code fails the build.
  Fix it. If it is a false alarm, such as G101 on a name that only looks like a
  password, add `// #nosec G101 -- reason` on that line.
- Some gosec versions report old code that CI accepts, so `scripts/check.sh` shows
  only findings on lines you changed. CI installs the version named in `ci.yaml`.
- CI also runs a spell checker (`typos.yml`), the race detector and `govulncheck`.
  `scripts/check.sh` does not.
- `examples/cicd-github-actions` is its own Go module, tested by CI. `go test ./...`
  in the root does not enter it.
