# Review instructions

The worst bugs here leak a user's token or secret, or change or delete the wrong
app. Next comes a release that breaks users' scripts, because merging to `main`
publishes at once. Any of these is always Important, even when it is unlikely.

## How to report

- Give a file and line as evidence for every claim about behavior.
- If a bug is one case of a pattern, say so, and list the other places.
- Style and naming are nits. Report five at most.
- Skip what CI already checks: formatting, lint, spelling, and the generated files
  `contracts/cli.json` and `contracts/api-types.ts`.

## Public repository

- No customer names, machine names, IP addresses, internal hostnames, incident
  details or private backend details, also not in tests, comments or notes.

## Safety for the user

- No token or secret in output, errors, logs, JSON or build arguments.
- A command that deletes or overwrites something names what it will change and asks
  first, unless the user passed a flag to skip the question.
- The organization and profile in use are respected. No silent fallback to another.
- New tests use a local test server and a temporary home folder.

## Compatibility

- Removed or renamed flags, commands and JSON fields are called out in the notes.
- Errors exit non-zero. `--output json` prints only JSON to standard output.
- `RELEASE_NOTES.md` has a new version, and its text matches the change.

## Changes to the checks

Read these closely: `.github/`, `.claude/`, `scripts/check.sh`, `.golangci.yml`,
`.goreleaser.yml`, `install.sh`. Flag a skipped test, a new `#nosec` without a
reason, or a removed check unless the pull request says why.
