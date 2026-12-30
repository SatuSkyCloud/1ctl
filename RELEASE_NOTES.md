# Release Notes

## Version 0.25.2 (30-12-2026)

`1ctl deploy` waits longer for a cloud build when the build did nothing wrong.

* Time in the queue no longer counts against the 15 minutes a build may take.
* If a build is interrupted on the server and starts again, it gets a full 15 minutes again, and
  the output says so. The whole wait is at most 45 minutes.
* When the wait does end, the message shows how to keep following the build.

## Version 0.25.1 (29-12-2026)

`1ctl deploy` reads `.dockerignore` the way Docker does.

* A pattern such as `docs/` or `*.md` now only leaves out files at the top of your project. Before,
  it also removed `src/pages/docs` or `src/content/index.md`, and the build failed or missed files.
  To leave something out in every folder, write `**/docs` or `**/*.md`.
* A `!` line can bring back a file inside an ignored folder, for example `docs` with
  `!docs/openapi.json`.
* `node_modules`, `.env` files, `.npmrc` and private keys such as `*.pem` are still left out in every
  folder when `.dockerignore` lists them.
* More files may be uploaded than before. Check that `.dockerignore` uses `**/` for anything
  private that is not at the top of your project.

## Version 0.25.0 (29-12-2026)

`1ctl deploy` can pass build arguments and build secrets to the image build.

* `--build-arg NAME=value` sets a value for an `ARG` in your Dockerfile. `--build-arg NAME` takes
  the value from your environment. Use this for public settings: build arguments can be read from
  the finished image.
* `--build-secret id=<id>,env=<VAR>` or `--build-secret id=<id>,src=<file>` makes a secret
  available to `RUN --mount=type=secret,id=<id>`. It is not stored in the image, and its value is
  masked in the build log.
* Both can also be listed in `satusky.toml`, under `[build.args]` and `[build.secrets]`. Secrets
  are named there by environment variable or file, never by value.

## Version 0.24.0 (26-12-2026)

* `1ctl logs` shows where each stored line came from: `[time] [release/copy] message`. Both are
  short codes. Lines with the same first code belong to the same release, and lines with the same
  second code to the same running copy. `--output json` has them as `release_tag` and `replica_tag`.

## Version 0.23.0 (26-12-2026)

For platform operators: an app can run on more than one machine.

* `1ctl admin deployment add-machine <app> --machine <machine>` lets a running app also use
  another machine. Later deploys keep all its machines.
* `1ctl admin deployment remove-machine <app> --machine <machine>` stops using one of them. The
  copies move to the other machines first, and the only machine of an app cannot be removed.

## Version 0.22.1 (25-12-2026)

* `1ctl deploy --wait` no longer reports a timeout for a new app that is already online. It
  asked for the new address before the DNS record existed, and the computer then remembered
  "not found" for up to 30 minutes. It now asks the domain's own name servers first, so your
  browser is not affected either.

## Version 0.22.0 (25-12-2026)

Deploys no longer lose settings silently.

* An app keeps its secrets when you deploy again, also when `satusky.toml` does not list them
  under `[secrets]`. To remove a secret, use `1ctl secret unset`. This is a change in the
  platform, so older versions of `1ctl` get it too.
* `1ctl deploy` now warns when a deploy removes environment variables from the app, and names
  them. Environment variables from `--env` and `[env]` still replace the old ones as a whole
  ([#172](https://github.com/SatuSkyCloud/1ctl/pull/172)).
* If a key is already stored as a secret, setting the same key as a plain environment variable
  is refused with an error that names the key.

## Version 0.21.0 (24-12-2026)

Volumes your app can write to, and a list of your newest builds.

* An app can now write to its own volumes when it does not run as root. New apps get this
  at their first deploy, existing apps at their next deploy, and `1ctl deploy` says so when
  it changes. New setting `volume_group` under `[app]` in `satusky.toml`: `auto` (default),
  `off`, or a group id. Set `off` for programs that refuse group-writable files, for example
  a Postgres data directory. `1ctl volumes inspect` shows the group
  ([#157](https://github.com/SatuSkyCloud/1ctl/issues/157),
  [#170](https://github.com/SatuSkyCloud/1ctl/pull/170)).
  Known limit: after a switch to an image with another uid, files the old user made with mode
  0644 stay read-only. See the README.
* New: `1ctl builds list` shows your newest cloud builds, so you can find a build ID again.
  Use `--app` for one app and `--limit` for more rows. It supports `-o json`
  ([#155](https://github.com/SatuSkyCloud/1ctl/issues/155),
  [#170](https://github.com/SatuSkyCloud/1ctl/pull/170)).

## Version 0.20.0 (24-12-2026)

Look up and follow a cloud build from any terminal.

* New: `1ctl builds status <build-id>` shows the state of one cloud build and, if it
  failed, a short reason. `1ctl builds logs <build-id>` prints its log; `--follow` keeps
  printing until the build ends and exits 1 if the build failed. Both support `-o json`
  ([#155](https://github.com/SatuSkyCloud/1ctl/issues/155),
  [#169](https://github.com/SatuSkyCloud/1ctl/pull/169)).
* When a command cannot find an app because its first build is still running, the error
  now points to `1ctl builds status`.

## Version 0.19.0 (23-12-2026)

Deploy results you can trust in CI, JSON logs, a clearer `doctor`, and a new command
for Postgres extensions.

* `1ctl deploy --wait` exits 1 with `DEPLOYMENT_SUPERSEDED` when a release with
  another image replaced this one before it was verified. Before, a broken build could
  look shipped. JSON output has `requested_generation` and `ready_generation`
  ([#163](https://github.com/SatuSkyCloud/1ctl/issues/163),
  [#166](https://github.com/SatuSkyCloud/1ctl/pull/166)).
* `1ctl -o json logs` prints one JSON object. Lines are sorted by time, oldest first.
  The table no longer prints `unknown` when the pod name is not supplied
  ([#156](https://github.com/SatuSkyCloud/1ctl/issues/156),
  [#167](https://github.com/SatuSkyCloud/1ctl/pull/167)).
* `1ctl doctor` labels its two HTTP checks, from the platform and from this machine,
  with URL and time. If only the platform check fails, it explains why and no longer
  exits 1 for it. The `HTTP` and `Smoke` lines in the table are replaced; existing JSON
  fields are unchanged ([#159](https://github.com/SatuSkyCloud/1ctl/issues/159),
  [#167](https://github.com/SatuSkyCloud/1ctl/pull/167)).
* New: `1ctl postgres extensions list|enable|disable`, for example to turn on `vector`
  ([#158](https://github.com/SatuSkyCloud/1ctl/issues/158),
  [#168](https://github.com/SatuSkyCloud/1ctl/pull/168)).

## Version 0.18.5 (22-12-2026)

A `1ctl doctor` fix and a Go security update. No change to other commands, flags or output.

* `1ctl doctor --app <name>` now checks only that app's deployment, reports an
  unknown app as an error, and keeps the HTTP smoke check targeted, instead of
  scanning the whole namespace
  ([#154](https://github.com/SatuSkyCloud/1ctl/issues/154),
  [#160](https://github.com/SatuSkyCloud/1ctl/pull/160)).
* Built with Go 1.26.12 and `golang.org/x/net` v0.64.0 for upstream security fixes
  GO-2026-7049, GO-2026-7051 and GO-2026-7052.

## Version 0.18.4 (26-11-2026)

Images without a numeric `USER` no longer need `USER 1000` in the Dockerfile
([#148](https://github.com/SatuSkyCloud/1ctl/issues/148),
[#150](https://github.com/SatuSkyCloud/1ctl/pull/150)). Needs backend v0.117.0 or later.

* The pre-build image-user check no longer stops the deploy. It prints that the
  image will run as uid 1000 and how to fix files copied as root
  (`COPY --from=build --chown=1000:1000 /app /app`).
* Named users: `node` is uid 1000 and keeps its file owners; `www-data` and
  `nginx` get their own `run_as_user`; any other name is told to set
  `run_as_user` to its uid.
* `1ctl deploy` prints `Runs as: uid 1000 (the image has no numeric non-root USER)`
  when the backend applied the platform default.
* README: new "Container user" section with a multi-stage Node/Next.js example.
* `1ctl deploy --wait` no longer times out on a new app whose URL already serves:
  it probes the public URL directly instead of waiting for the backend DNS check,
  and an app without a readiness probe no longer fails the wait
  ([#146](https://github.com/SatuSkyCloud/1ctl/issues/146),
  [#149](https://github.com/SatuSkyCloud/1ctl/pull/149)).

## Version 0.18.3 (25-11-2026)

Dependency updates only. No change to commands, flags or output.

* `golang.org/x/net` 0.26.0 → 0.55.0 and `golang.org/x/term` 0.43.0 → 0.48.0 (with
  `golang.org/x/sys` 0.50.0), picking up upstream bug and security fixes
  ([#144](https://github.com/SatuSkyCloud/1ctl/pull/144),
  [#125](https://github.com/SatuSkyCloud/1ctl/pull/125)).
* CI: the spelling check uses `crate-ci/typos` 1.52.2
  ([#124](https://github.com/SatuSkyCloud/1ctl/pull/124)).

## Version 0.18.2 (24-11-2026)

`1ctl deploy` now also catches a Dockerfile that runs as root before the build.

* `1ctl deploy` stops before the build when the final stage of the Dockerfile has no `USER`,
  or ends with `USER root`, `USER 0` or `USER 0:0`, and `run_as_user` is not set. Docker then
  runs the container as root, and the platform only runs non-root containers, so the pod
  failed forever with `container has runAsNonRoot and image will run as root`. The message
  gives both fixes: `run_as_user = 1000` under `[app]` in `satusky.toml`, or `USER 1000` in
  the Dockerfile ([#135](https://github.com/SatuSkyCloud/1ctl/issues/135)).
* Only the final build stage counts, and the last `USER` in it wins. A final stage built
  `FROM` an earlier stage inherits that stage's `USER`.
* Base images that already run as a non-root user, such as distroless `:nonroot`,
  `nginxinc/nginx-unprivileged`, Chainguard and Bitnami images, are not blocked. `USER` and
  `FROM` lines that use a variable, such as `USER $APP_USER`, are not checked.

## Version 0.18.1 (23-11-2026)

Four `1ctl deploy` fixes: Dockerfiles with build-arg variables in `FROM` deploy again, the Dockerfile is always uploaded, root-anchored `.dockerignore` patterns work, and a Dockerfile `USER` the platform cannot start is caught before the build.

* **`1ctl deploy`** accepts a `FROM` line that uses an `ARG` variable, such as
  `FROM node:${NODE_VERSION}-slim`. Docker fills these in at build time, so the CLI no
  longer rejects them ([#130](https://github.com/SatuSkyCloud/1ctl/issues/130)).
* `FROM --platform=...`, heredocs (`RUN <<EOF`) and `MAINTAINER` no longer fail validation.
* An invalid Dockerfile now reports its own problems. Before, `1ctl deploy` said that no
  Dockerfile existed, or silently built a different Dockerfile from a common location.
* Dockerfile validation errors list every problem with its line number, for example
  `line 9: invalid base image format 'bad!image'`. Before, they only named the file.
* **`1ctl deploy`** always uploads the Dockerfile it builds, even when `.dockerignore` lists it,
  as `docker build` does. Before, the build failed with `lstat .../Dockerfile: no such file or
  directory` ([#133](https://github.com/SatuSkyCloud/1ctl/issues/133)). A Dockerfile outside the
  project folder, or a symlinked one, is now refused before the upload with a clear message.
* `.dockerignore` patterns that start with `/`, such as `/node_modules` and `/.git`, now
  exclude those folders. Before, they matched nothing, so large folders were uploaded and the
  upload could fail with `HTTP 413`. A 413 now says how large the upload was and what to
  exclude ([#132](https://github.com/SatuSkyCloud/1ctl/issues/132)).
* `1ctl deploy` stops before the build when the Dockerfile runs as a named user (for example
  `USER node`) and `run_as_user` is not set. The platform cannot start such a container, so it
  stayed in `reconciling`. The message gives both fixes: `run_as_user = 1000` under `[app]` in
  `satusky.toml`, or `USER 1000` in the Dockerfile
  ([#135](https://github.com/SatuSkyCloud/1ctl/issues/135)).
* `1ctl deploy --wait` and `1ctl app events` show the server's explanation and fix when a
  workload cannot start.

## Version 0.18.0 (22-11-2026)

See whether a custom domain is live on the SatuSky edge.

* **`1ctl domains add`**, **`domains check`** and **`domains setup`** print a new
  **Edge** line: publishing, published (automatic), not published, failed, or not
  eligible. Not eligible means the domain's zone is not managed by SatuSky; the
  line then suggests contacting support.
* SatuSky is rolling out automatic edge publishing for new custom domains, zone by
  zone: once a domain's DNS points at SatuSky it is published without a manual
  step, so it no longer fails TLS with "unrecognized name" in the meantime. The
  Edge line shows whether that has happened for your domain.
* Older backends send no edge status; the output is then unchanged.

## Version 0.17.0 (22-11-2026)

Clearer sign-in, and the Homebrew install no longer trips macOS Gatekeeper.

* **`1ctl auth login`** explains what to do instead of printing a raw 401. With no
  token it tells you to create one in the console (API Tokens) and run
  `1ctl auth login --token <token>`. When a token is rejected it names the API URL
  used and says whether the rejected token was the one saved by an earlier login;
  tokens created before 14-11-2026 no longer work, so create a new one.
* Pasted tokens are cleaned up before they are sent: surrounding spaces, quotes,
  `<...>` and a `Bearer ` prefix are removed. A value that is not an API token, an
  expired token (with its expiry date) or a browser session token is reported
  locally, without calling the API. `1ctl auth status` uses the same checks.
* **Homebrew:** the `satuctl` cask now also installs the command as `satuctl`
  (the command is still `1ctl`), and clears the macOS quarantine flag after
  install so the first run is not blocked. Upgrade with
  `brew update && brew reinstall --cask SatuSkyCloud/tap/satuctl`.

## Version 0.16.0 (13-11-2026)

Marketplace apps are private by default: their TCP endpoints (NATS, Redis, MongoDB,
Postgres, Convex, Minecraft, ...) get a public port only when you ask for one.

* **`1ctl marketplace deploy <app> --public`** and **`1ctl nats create <name> --public`**
  give the app's TCP endpoints a public port. Without `--public` the app is reachable
  only inside the cluster, and `1ctl marketplace outputs` shows the in-cluster address.
* **`1ctl app public enable|disable <app>`** turns the public port on or off for an
  app that is already running. The app is not restarted; the change applies within
  about a minute and the outputs switch between the public and the in-cluster address.
  Apps that already had a public port before this change keep it until you disable it.
* Needs platform v0.111.0 or later. Against an older platform `--public` is ignored and
  `app public` fails with not found.

## Version 0.15.0 (11-11-2026)

See the credentials a marketplace app was provisioned with, and see why a managed
service is not healthy instead of a bare status.

* **`1ctl marketplace outputs <app>`** lists the credentials and other outputs an
  app's package declares (names and whether they are sensitive, never values), and
  **`--reveal <name>`** prints one value on its own so it can be piped. For example a
  new SiYuan instance opens on an access-code lock screen; its code is
  `1ctl marketplace outputs <app> --reveal access-auth-code`. Takes a deployment ID or
  an app name in the current namespace. Needs platform v0.108.0 or later.
* **`1ctl convex status`** now shows the storage bucket setup: `Storage buckets:
  ready/pending/failed`, failed attempts, the error and the last log lines. A failed
  bucket setup is why an instance reports `degraded` (reads work, every write fails).
  Needs platform v0.107.0 or later; older platforms simply show nothing extra.
* **`1ctl postgres status`** shows the external access phase and error, so a database
  that is healthy inside the cluster but not reachable from outside says why.
* Built with Go 1.26.11, which fixes GO-2026-6859 in `net/http`.

## Version 0.14.0 (29-10-2026)

A super-admin command to move a running app off one machine and onto another.

* **`1ctl admin deployment move <app> --from <machine> --to <machine>`** — swaps the
  machine an app runs on with a rolling update. The target gets the same checks as
  automatic placement, and the old machine is released only after the new pods are
  Ready. Only stateless renter apps with no rollout in progress can move. Use
  `--deployment-id` instead of the app name if needed, and `--yes` to skip the prompt.
* Needs platform v0.96.0 or later, which also fixes "Missing authentication" on
  admin commands for API-token logins.
* Built with Go 1.26.10, which fixes GO-2026-6809 in `crypto/x509`.

## Version 0.13.9 (17-10-2026)

An operator command for a machine that the platform has stopped reconciling, and
honest errors on two commands that no longer work.

* **`1ctl admin machine-state-retire <machine-id> --generation N`** — clears a
  dead-lettered machine-state event. The platform refuses to queue reconciliation while
  a dead-letter exists for the same machine and generation, and a generation never
  advances on its own, so without this a single dead-letter is permanent. In production
  that froze three machines for six weeks and reduced the placement pool to two nodes,
  one of them a machine named `test`.
* `--generation` is required rather than defaulted: retiring the wrong generation clears
  a different incident than the one you are looking at. A zero count is reported as a
  note, because "nothing was dead-lettered" and "four were retired" mean different
  things.
* **`admin deployment adopt` and `admin routing-adopt`** now fail immediately with an
  explanation instead of calling endpoints that were deliberately unregistered. They no
  longer require flags that could never have been acted on.

## Version 0.13.8 (12-10-2026)

A pre-push gate, so the checks that only ran in CI now run before you push.

* Contract freshness, `gofmt`, `go vet`, `golangci-lint` and `actionlint` all
  existed as CI jobs. The `Taskfile` had the first two as tasks that nothing ran,
  so a stale generated contract failed twenty minutes after the push instead of
  before it — which is exactly what happened to `run_as_user` (#644). The fix
  afterwards was to run the check by hand and commit the result.
* Enable once per clone:

  ```
  pre-commit install --hook-type pre-push
  ```

* It runs exactly the checks CI runs, so there is nothing new to keep in sync.
  Tests are deliberately excluded: they are minutes, not seconds.
* The file records the one setup trap: `golangci-lint` refuses to load the config
  when its build Go is older than `go.mod`'s, and a plain `go install` can produce
  that. The command that matches what CI installs is in the file.

## Version 0.13.7 (12-10-2026)

`[app] run_as_user` lets an app declare the uid its container runs as.

* The platform runs every container as non-root, but the kubelet cannot verify an
  image whose `USER` is a name — `nginx`, for example — against that, so the
  container never starts:

  ```
  CreateContainerConfigError: container has runAsNonRoot and image has non-numeric
  user (nginx), cannot verify user is non-root
  ```

  The hostname answers 503 and the only clue is a container status no UI surfaces.
* Two apps were kept alive with hand-built images carrying a numeric `USER`
  instead — `strikezone-landing:user101-*` and `wedding-knot-app-dev:user1001-*`.
  Neither tag is produced by any workflow, and one of them became a four-day
  outage.
* `run_as_user` is optional. Unset leaves the kubelet to infer the user from the
  image exactly as before, so deployments that do not need it are unchanged.
  `0` is refused in config validation and by the platform: it is root, and it
  contradicts the non-root policy the platform applies to every container.

Configure it beside the Dockerfile that determines the uid:

```toml
[app]
run_as_user = 101
```

## Version 0.13.6 (12-10-2026)

`--wait` verifies the address your users open — for real this time.

* 0.13.5 fixed the application-mode wait loop, but a deploy takes the atomic path,
  which returns early, and that path had its own call sites reporting and
  smoke-testing the ingress's managed `<random>.satusky.com` hostname. That hostname
  is fronted by Cloudflare, so the check tested Cloudflare's treatment of the
  runner's IP rather than the deployment, and it never passed on CI.
* Both call sites now use the same decision as the wait loop, so the address
  verified, the address waited on, and the address printed are the same one.
* Verified against a live app before release:

      💡 Waiting for app to respond at https://dev.strikezone.futurify.my...
      ✅ Public smoke check … succeeded at: https://dev.strikezone.futurify.my

## Version 0.13.5 (12-10-2026)

`deploy --wait` verifies the hostname your users actually open.

* The post-deploy smoke probed the ingress's managed `<random>.satusky.com` hostname,
  which is fronted by Cloudflare, instead of the app's custom domain, which is served
  by the Satusky edge. From a CI runner the first never answered, so `--wait` looped
  until it timed out even when the platform reported the deployment verified and
  reachable — and every workflow on the platform had to fall back to
  `--wait-mode workload`, which skips public-health verification altogether.
* A custom domain attaches as an ingress alias, so the verifier now prefers a
  non-redirect custom alias and falls back to the managed hostname. Redirect aliases
  (`www` -> apex) are skipped: they point at their target rather than serving the app.

Once this ships, `--wait` is usable again and `--wait-mode workload` stops being the
default answer for apps whose health endpoint is not `/health`.

## Version 0.13.4 (12-10-2026)

Ships the change 0.13.3 described.

* 0.13.3 was tagged from the release-notes commit before the fix landed, so its binaries
  do not contain it. Nothing else differs: this release carries
  `1ctl profile create` becoming idempotent — an existing profile pointing at the same
  API URL is success, a profile pointing elsewhere is still an error, and the message
  now names both URLs.

## Version 0.13.3 (12-10-2026)

`1ctl profile create` can be run more than once.

* `profile create` no longer fails when the profile already exists. It is used as a
  bootstrap — create the profile, select it, log in — and jobs commonly do that in
  more than one step. The second call used to exit 1 with "profile 'x' already
  exists", which broke whole pipelines and pushed every workflow on the platform to
  write `|| true` after it.
* An existing profile pointing at the same API URL is now success, and the command
  says so rather than reporting a creation that did not happen. A profile pointing
  at a *different* URL is still an error, and the message now names both URLs and
  the way out.
* `profile create <name>` with no `--url` leaves an existing profile's URL alone.

## Version 0.13.2 (11-10-2026)

The post-deploy smoke resolves through the system resolver instead of 8.8.8.8.

* Fix `internal/deploy/smoke.go` pinning DNS to a hardcoded `8.8.8.8`. That address
  is unreachable from many environments — a GitHub Actions runner among them — so
  the lookup failed, the smoke never passed, `VerifyApplication()` was always
  false, and deployments ended at "timeout waiting for verified deployment
  readiness" with a healthy workload and every platform-side check green.
  This is #605's defect in the client, fixed the same way that was.
* Add `SMOKE_DNS_RESOLVER` to pin a specific server for environments whose default
  resolver cannot see the edge.
* Toolchain Go 1.26.9, with `go 1.26.0` declared in `go.mod`, where the
  standard-library advisories the security scan reported are fixed.

Once this ships, `--wait-mode workload` is no longer needed for apps whose health
endpoint is not `/health`.

## Version 0.13.1 (08-09-2026)

Accelerated cloud builds now honor the explicit CLI flag.

* Fix `1ctl deploy --fast` losing its parsed value while project configuration
  is merged. The backend now receives `builder=depot` as requested instead of
  silently falling back to Buildx.
* Add regression coverage for explicit `--fast` flag propagation.
* Verified against the dev backend: Depot completed the build on its first
  attempt in 26.4 seconds and the resulting workload became available.

## Version 0.13.0 (07-09-2026)

Managed Convex, deployment readiness and machine-readable output fixes.

* Add `1ctl convex create/list/get/status/connection/credentials/redeploy/delete`
  for managed Convex with isolated Spaces provisioning. Engine checks prevent
  accidental mutations of other database types; ambiguous names fail closed.
  Connection output hides secrets, general output omits legacy annotations,
  and JSON deletion requires `--yes`. Provisioning remains asynchronous and
  workload status does not claim public DNS/HTTPS verification.
* Document repeatable curl upgrades, checksum verification, published-release
  selection and PATH conflicts with Homebrew. macOS signing remains deferred.

* JSON deployment deletion requires explicit `--yes`, sends resource previews
  to stderr, and keeps stdout limited to the backend deletion operation.

* `deploy --wait` checks DNS and route readiness for the actual requested
  hostname, retries pending observations within a bounded deadline, and rejects
  status returned for a different hostname. Workload readiness alone does not
  prove a public URL is ready.
* Public health verification rediscovers ingress while reconciliation is in
  progress instead of relying on an early, incomplete route lookup.
* Atomic `deploy --wait -o json` waits for the result and emits one JSON result;
  deployment progress no longer contaminates stdout, and remote-build logs go
  to stderr in JSON mode. `application_verification.source=client_public_http`
  distinguishes a successful CLI public-health probe from backend observations.
* Marketplace deployment acceptance remains asynchronous: a queued deployment
  is not reported as ready or treated as a failed strict health check. JSON mode
  emits the accepted response as one JSON document without table output.
* Marketplace `--hostname` resolves machine names to stable IDs and deduplicates
  selections; explicit machine IDs remain supported. Server ownership and
  placement eligibility checks still apply.
* Update the PostgreSQL example to pgx 5.9.2, removing its outdated x/crypto
  dependency; align its build image with the CLI CI Go toolchain.

Operational note: validate against the dev backend's DNS/readiness fixes before
merging. Main CI automatically tags this version and starts release publishing;
the PR is the release gate. Existing instances are not redeployed by a CLI update.

## Version 0.12.0 (04-09-2026)

Interactive AI developer copilot: `1ctl chat`.

* `1ctl chat` REPL with three modes — **Advisor** (answers SatuSky questions),
  **Operator** (drives the real `1ctl` binary to provision, deploy and diagnose,
  read-only commands run automatically, mutations are confirmed), and **Builder**
  (analyzes the current project and scaffolds `satusky.toml` + GitHub Actions CI).
* Provider choice of **OpenAI, Claude or DeepSeek** via OpenAI-compatible chat
  completions; connect once with a hidden key input (tested with a real message),
  or via `OPENAI_API_KEY` / `ANTHROPIC_API_KEY` / `DEEPSEEK_API_KEY`.
* One-shot mode for scripting: `1ctl chat "<prompt>"`.
* Slash commands: `/connect`, `/switch`, `/providers`, `/model`, `/status`,
  `/tools`, `/ask`, `/go`, `/skill`, `/clear`, `/export`, `/help`, `/exit`.
* Safety: API keys stored in `~/.satusky/chat.json` (mode 0600), shell/file tools
  sandboxed to the working directory with traversal and symlink guards, per-command
  timeouts, and destructive-pattern refusal.

## Version 0.11.1 (29-07-2026)

This patch release hardens the copy-paste managed messaging workflow.

* `1ctl nats create` now prints only private-service next steps, including exact
  status and credential commands, without misleading public-domain guidance.
* `1ctl secret create` accepts owner-only `--from-file` input without exposing
  values in process arguments. The backend projects accepted secret changes
  and performs the required rollout; the CLI does not issue a second restart.
* Adds the complete `examples/managed-nats` application used by the managed
  NATS guide.
* Release tags are now created only for the exact `main` commit that passed CI.

## Version 0.11.0 (27-06-2026)

Complete CLI framework upgrade (`urfave/cli` v2→v3), positional args for all resource-targeting commands, structured command packages, config v2 sections, and new `app` / `postgres` / `config` commands.

### BREAKING CHANGES — Positional Args

24 commands now use positional `<target>` args instead of `--id` / `--name` flags:
- **profile**: `use <name>`, `delete <name>`
- **machine**: `get <id|name|num>`, `delete`, `inspect`, `logs`, `events`, `update`, `usage get`, `usage cost`
- **volumes**: `detach <vol>`, `delete <vol>` (with optional `--id` / `--app` fallback)
- **org**: `switch <org-id|org-name|num>` (UUID auto-detect, optional `--org-id` / `--org-name` flags)
- **domains managed**: `add <domain>`, `verify <domain>`, `delete <domain>`
- **token**: `get <id>`, `enable <id>`, `disable <id>`, `delete <id>`
- **notifications**: `delete <id>`
- **audit**: `get <id>`
- **pricing**: `get <id>`
- **ingress**: `delete <id>`
- **domains**: `purchase-status <intent-id>`
- **service**: `delete <service-id>`
- **profile / org / token**: `create <name>` (was `--name`)

Pattern: `1ctl <resource> <action> <target> [flags]`. UUID auto-detection, `-o json` support preserved on all commands.

### Certificate status migration

`1ctl issuer` is retired. TLS is automatic; use deployment status or `1ctl domains check` to verify certificate readiness.

### New Commands

* **`1ctl valkey`**: Private managed Valkey services with persistent placement.
  - `valkey create <name>` uses validated automatic machine placement.
  - `valkey create <name> --machine-id <id>` pins a new service to a specific eligible machine.
  - The selected machine is durable intent and is reused by update, redeploy, and restart workflows.
  - Workloads require the selected machine to remain rentable and open for marketplace admission.

* **`1ctl app`**: Application lifecycle management (splits from `deploy`).
  - `app list` — list all deployed applications.
  - `app get <name>` — get application details (accepts UUID or app label).
  - `app status <name>` — check application status with `--watch` for real-time updates.
  - `app delete <name>` — delete application (`-y`/`--yes` for non-interactive).
  - `app restart <name>` — restart application.
  - `app releases <name>` — list release history.
  - `app rollback <name> <version>` — rollback to a specific version.
  - `app open <name>` — open application URL in browser.
  - `app scale <name> <count>` — scale replicas.
  - `deploy <subcommands>` continue to work for backward compatibility; both share the same handler code.

* **`1ctl postgres`**: Managed PostgreSQL databases.
  - `create` — provision a managed Postgres instance (name, version, instances, storage, CPU/memory).
  - `list` — list all Postgres instances.
  - `get <id>` — get instance details.
  - `destroy <id>` — destroy an instance (`-y`/`--yes`).
  - `connect <id>` — print connection string.
  - `proxy <id>` — start a local SOCKS5 proxy (`--bind-addr`, `--local-port`).
  - `user` — manage database users (create, list, delete).
  - `access` — manage CIDR-based access rules (add, list, remove).

* **`1ctl config`**: Primary name for environment variable management (alias for `env`).
  - `config create`, `config list`, `config unset`.
  - `env` and `environment` aliases still work.

* **`1ctl doctor`**: Platform diagnostics command (auth, zones, clusters, deployments, smoke).
  - `--deployment-id` / `--config` for targeted mode (always runs smoke).
  - `--smoke` flag to opt into namespace-wide smoke checks.
  - `--health-path` for app-level path probing with strict 2xx/3xx semantics.
  - Outputs both structured JSON (`-o json`) and human-readable tables.
  - Smoke failures are always warnings, never hard errors.

### CLI Framework & Architecture

* **`urfave/cli` v2 → v3 migration**: Complete rewrite of all CLI wiring.
  - `cli.App` → `cli.Command` with `EnableShellCompletion: true`.
  - Actions/handlers take `(ctx context.Context, cmd *cli.Command) error`.
  - `Before` hooks return `(context.Context, error)` — context passes through the chain.
  - `EnvVars` → `Sources: cli.EnvVars(...)`.
  - `Destination` binding used on flags for direct struct population.
  - `UseShortOptionHandling` removed (default in v3).
  - `IsSet` not available in v3; user-set flags tracked manually via `UserSetFlags` map in deploy merge logic.

* **Sub-package command pattern**: Every command group now lives in `internal/commands/<name>/` with three standard files:
  - `command.go` — flag constants, input structs, CLI wiring.
  - `handlers.go` — action handler logic.
  - `command_test.go` — command tree structure tests.
  - `internal/commands/cmd.go` re-exports all public constructors for a flat API surface.

* **Command grouping**: Help output now organizes commands into categories:
  - Core workflow (`init`, `launch`, `deploy`, `app`, `logs`, `doctor`)
  - Applications (`domains`, `config`, `secret`, `volumes`)
  - Data (`postgres`)
  - Infrastructure (`machine`, `cluster`)
  - Catalog (`marketplace`)
  - Account (`auth`, `profile`, `org`, `user`, `token`)
  - Billing & operations (`credits`, `pricing`, `audit`, `notifications`, `completion`)

### Features

* **Post-deploy smoke testing**: After `deploy --wait` succeeds, the CLI probes the public URL to verify real-world reachability.
  - Default behaviour (no `--health-path`): 401/403/404 are accepted as proof of platform reachability (DNS/TLS/routing proven). Only 5xx and connection errors fail the check.
  - With `--health-path` set: success requires 2xx/3xx. Failure blocks the deploy.
  - Non-strict smoke failures are warnings, not deploy-blocking errors.

* **Logs degradation awareness**: `GetStoredLogs` now returns `DeploymentLogsMeta` with explicit `source`, `degraded`, `fallback_reason`, and `fallback_source` fields. The `1ctl logs` command surfaces a clear warning when Loki is unavailable and the response fell back to stored deployment logs.

* **Machine tag expressions**: `--machine-tag` supports key=value matching (e.g., `tier=compute`). `--machine-tag-expr` evaluates native Go AST expressions with `&` (AND), `|` (OR), and parentheses grouping. Keys without `satusky.com/` prefix are automatically prefixed.

* **Shell completion overhaul**:
  - `1ctl completion install` auto-detects shell (bash, fish, zsh, PowerShell) and installs completions.
  - Custom bash completion engine with descriptions and subcommand-aware suggestions.
  - All commands have `EnableShellCompletion: true`.

* **`--app` flag**: Universal app name resolution via `ResolveDeploymentID`. Now supported on deploy subcommands, volumes, logs, doctor, secret, and env/config commands.

* **CLI usability fixes**:
  - `-o`/`--output` flags normalized to global position.
  - `-o json` support added for all remaining commands.
  - Deprecated `storage`/`volume` redirects to `1ctl volumes`.
  - `-y` alias added to `app delete --yes`.
  - Removed unnecessary aliases (`notif`, `api-token`, `price`, `tag`, `tags`).
  - Consistent naming: `destroy` → `delete` across all commands.

### Config v2 — `satusky.toml` Restructuring

* **New sections**: `[build]`, `[checks]`, `[deploy]`, `[env]`.
  - `[app]` — identity and resources (name, port, cpu, memory, domain, zone).
  - `[build]` — `dockerfile`, `fast_build`.
  - `[checks]` — `health_path` for smoke testing.
  - `[deploy]` — `strategy`, `rolling_max_surge`, `rolling_max_unavailable`, `machine_tag`, `wait_for`.
  - `[env]` — non-sensitive environment variables (secrets via `1ctl secret`).
* **Backward compatibility**: `Normalize()` auto-migrates legacy `[app].*` fields to the new sections on load. Existing `satusky.toml` files work without changes.
* `health_path` validated by `ValidateURLPath()` — must start with `/`.

### Bug Fixes

* Removed dead `SmokePathExplicit` field from deploy types.
* Fixed `--machine-tag` shadowing by `mergedInput` field.
* Fixed `GetMachineLabels` URL escaping.
* Fixed domains `purchase-status` positional arg resolution.
* Fixed service `delete` positional arg resolution.
* Fixed profile/org/token `create` to use positional `<name>`.
* Fixed deploy custom domain reuse when `--domain` is not set.
* Fixed frontend nginx asset permissions in example Dockerfile.
* Suppressed `errcheck` lint warnings for `Body.Close()` and test `Fprintf` calls.

### Documentation

* All 12 user journey guides audited and rewritten against live CLI output (122 command verifications).
  - TOML format: added `[app]` section headers to all deployment guides.
  - JSON field names corrected: `name` → `app_label`, `url` → `domain`, `cpu` → `cpu_request` / `cpu_limit`, `memory` → `memory_request` / `memory_limit`, `status: 'running'` → `status: 'completed'`.
  - Deploy output format corrected to match current step-by-step output.
  - Releases table columns and status values corrected (`inactive` → `superseded` / `rolled_back`).
  - Removed `--wait` from `deploy rollback` (flag does not exist).
  - Removed `--config` from `secret list` (flag does not exist).
  - Added `-y` flag for non-interactive rollback/destroy.
* New `examples/fullstack-api/` reference project exercising all 40+ `satusky.toml` fields across 8 sections (`app`, `build`, `checks`, `deploy`, `volume`, `hpa`, `vpa`, `pdb`, `multicluster`, `env`) with staging override example.
* New `ARCHITECTURE_ANALYSIS.md` with root cause analysis for test issues.
* New `TEST_REPORT.md` with full test results and known issues.
* New `context.md` with project context documentation.
* Added shell completion section to README.

## Version 0.10.0 (19-06-2026)

Platform diagnostics, post-deploy smoke testing, Loki degradation awareness, and a fully verified documentation suite.

### New Commands

* **`1ctl doctor`**: Diagnoses auth, backend reachability, zones, clusters, and live deployments in a single pass.
  - `--deployment-id` / `--config` for targeted mode (always runs smoke).
  - `--smoke` flag to opt into namespace-wide smoke checks.
  - `--health-path` for app-level path probing with strict 2xx/3xx semantics.
  - Outputs both structured JSON (`-o json`) and human-readable tables.
  - Smoke failures are always warnings, never hard errors.
* Added bash, fish, and PowerShell completions for `doctor` and `deploy --health-path`.

### Features

* **Post-deploy smoke testing**: After `deploy --wait` succeeds, the CLI probes the public URL to verify real-world reachability.
  - Default behaviour (no `--health-path`): 401/403/404 are accepted as proof of platform reachability (DNS/TLS/routing proven). Only 5xx and connection errors fail the check.
  - With `--health-path` set: success requires 2xx/3xx. Failure blocks the deploy.
  - Non-strict smoke failures are warnings, not deploy-blocking errors.
  - `health_path` can be set in `satusky.toml` `[app]` section or via `--health-path` flag.
* **Logs degradation awareness**: `GetStoredLogs` now returns `DeploymentLogsMeta` with explicit `source`, `degraded`, `fallback_reason`, and `fallback_source` fields. The `1ctl logs` command surfaces a clear warning when Loki is unavailable and the response fell back to stored deployment logs.
* **CLI usability fixes**:
  - Commands can be invoked by alias (e.g., `1ctl d` for `deploy`).
  - `-o`/`--output` flags normalized to global position so urfave/cli parses them correctly regardless of placement.
  - Deprecated `storage`/`volume` commands now print a helpful redirect to `1ctl volumes`.

### Config

* `health_path` field added to `[app]` section of `satusky.toml`. Validated by `ValidateURLPath()` — must start with `/`.

### Documentation

* All 12 user journey guides audited and rewritten against live CLI output (122 command verifications).
  - TOML format: added `[app]` section headers to all deployment guides.
  - JSON field names corrected: `name` → `app_label`, `url` → `domain`, `cpu` → `cpu_request` / `cpu_limit`, `memory` → `memory_request` / `memory_limit`, `status: 'running'` → `status: 'completed'`.
  - Deploy output format corrected to match current step-by-step output.
  - Releases table columns and status values corrected (`inactive` → `superseded` / `rolled_back`).
  - Removed `--wait` from `deploy rollback` (flag does not exist).
  - Removed `--config` from `secret list` (flag does not exist).
  - Added `-y` flag for non-interactive rollback/destroy.
* New `examples/fullstack-api/` reference project exercising all 40+ `satusky.toml` fields across 6 sections (`app`, `volume`, `hpa`, `vpa`, `pdb`, `multicluster`) with staging override example.

### Bug Fixes

* Removed dead `SmokePathExplicit` field from deploy types (was set but never read; `StrictSmoke` already captures the same value).
* Suppressed `errcheck` lint warnings for `Body.Close()` and test `Fprintf` calls.
* Fixed frontend nginx asset permissions in example Dockerfile.

## Version 0.9.1 (15-06-2026)

Machine inventory management and diagnostics for BYOA operators.

### Deployment Builds

* **`deploy --fast` added**: requests the accelerated Depot-backed cloud builder before deployment.
  - The default deploy path still uses the platform build service.
  - `--fast` sends `builder=depot` to the backend build API; the backend owns the Depot project/token configuration.
  - `--fast` is ignored when `--image` is supplied because pre-built images skip cloud builds entirely.
* **`satusky.toml` supports `fast_build = true`** under `[app]` to opt a project into the accelerated builder by default.
  - CLI precedence remains: explicit `--fast` overrides config; `--image` still skips all build paths.
  - Pricing for accelerated builds is intentionally not surfaced yet; this is a platform capability flag only.
* Build documentation and status text now refer to generic cloud builds instead of Kaniko-specific implementation details.

### New Commands

* **`machine get <machine-id|name|numeric-id>`**: shows the full owned machine inventory record.
* **`machine create`**: creates an owned machine inventory record with region, zone, hardware specs, pricing tier, monetization, recommendation, Talos/Kubernetes version, and optional organization scope.
* **`machine update <machine-id|name|numeric-id>`**: updates the same mutable inventory fields while preserving ownership and omitted existing values.
* **`machine delete <machine-id|name|numeric-id>`**: decommissions an owned machine through the authenticated machine API instead of hard-deleting the database row.
* **`machine inspect <machine-id|name|numeric-id>`**: combines machine details, hardware inspection, SatuSky node labels, and Talos status in one command.
* **`machine logs <machine-id|name|numeric-id>`**: fetches SideroLink, Talos, and Kubernetes discovery/config logs with source, component, tail, since, and text filters.
* **`machine events <machine-id|name|numeric-id>`**: fetches recent runtime events for a machine.

### Reliability And Safety

* Machine references now resolve from the authenticated user's owned machine list, so name-based updates and deletes cannot accidentally target someone else's machine.
* Main API calls from `1ctl` now preserve the `/v1` API prefix when deriving non-CLI machine endpoints from the configured `/v1/cli` URL.
* The default machine type for new records is now `worker`, matching backend-supported machine types.

## Version 0.9.0 (02-06-2026)

CPU request and burst semantics are now explicit for shared-resource deploys.

### Features

* **Explicit CPU fraction flags**:
  - Added `--cpu-request` for guaranteed scheduler reservation.
  - Added `--cpu-limit` for burst ceiling.
  - Kept `--cpu` as a backward-compatible alias for `--cpu-limit`.
* **Shared-tier defaults**:
  - Default deploy shape is now `250m` request with `1` vCPU burst.
  - `1ctl launch` writes `cpu_request` and `cpu_limit` into `satusky.toml`.
  - Existing `cpu` config entries remain supported as legacy burst limits.

### Documentation

## Version 0.9.1 (15-06-2026)

Machine inventory management and diagnostics for BYOA operators.

### Deployment Builds

* **`deploy --fast` added**: requests the accelerated Depot-backed cloud builder before deployment.
  - The default deploy path still uses the platform build service.
  - `--fast` sends `builder=depot` to the backend build API; the backend owns the Depot project/token configuration.
  - `--fast` is ignored when `--image` is supplied because pre-built images skip cloud builds entirely.
* **`satusky.toml` supports `fast_build = true`** under `[app]` to opt a project into the accelerated builder by default.
  - CLI precedence remains: explicit `--fast` overrides config; `--image` still skips all build paths.
  - Pricing for accelerated builds is intentionally not surfaced yet; this is a platform capability flag only.
* Build documentation and status text now refer to generic cloud builds instead of Kaniko-specific implementation details.

### New Commands

* **`machine get <machine-id|name|numeric-id>`**: shows the full owned machine inventory record.
* **`machine create`**: creates an owned machine inventory record with region, zone, hardware specs, pricing tier, monetization, recommendation, Talos/Kubernetes version, and optional organization scope.
* **`machine update <machine-id|name|numeric-id>`**: updates the same mutable inventory fields while preserving ownership and omitted existing values.
* **`machine delete <machine-id|name|numeric-id>`**: decommissions an owned machine through the authenticated machine API instead of hard-deleting the database row.
* **`machine inspect <machine-id|name|numeric-id>`**: combines machine details, hardware inspection, SatuSky node labels, and Talos status in one command.
* **`machine logs <machine-id|name|numeric-id>`**: fetches SideroLink, Talos, and Kubernetes discovery/config logs with source, component, tail, since, and text filters.
* **`machine events <machine-id|name|numeric-id>`**: fetches recent runtime events for a machine.

### Reliability And Safety

* Machine references now resolve from the authenticated user's owned machine list, so name-based updates and deletes cannot accidentally target someone else's machine.
* Main API calls from `1ctl` now preserve the `/v1` API prefix when deriving non-CLI machine endpoints from the configured `/v1/cli` URL.
* The default machine type for new records is now `worker`, matching backend-supported machine types.

## Version 0.9.0 (02-06-2026)

CPU request and burst semantics are now explicit for shared-resource deploys.

### Features

* **Explicit CPU fraction flags**:
  - Added `--cpu-request` for guaranteed scheduler reservation.
  - Added `--cpu-limit` for burst ceiling.
  - Kept `--cpu` as a backward-compatible alias for `--cpu-limit`.
* **Shared-tier defaults**:
  - Default deploy shape is now `250m` request with `1` vCPU burst.
  - `1ctl launch` writes `cpu_request` and `cpu_limit` into `satusky.toml`.
  - Existing `cpu` config entries remain supported as legacy burst limits.

### Documentation

* Updated deploy examples to use `--cpu-request 250m --cpu-limit 1`.
* Documented that `cpu_request` is the reserved baseline and `cpu_limit` is the burst ceiling.

## Version 0.8.4 (19-05-2026)

Urgent CLI reliability and diagnostics fixes for the v1 contract.

### Bug Fixes

* **`deploy --wait` now reports workload readiness separately from public URL readiness**: the command no longer implies that a deployment URL is live when DNS or route attachment is still pending.
  - Workload health and public URL readiness are rendered as separate final states.
  - If pods are healthy but the public URL is not ready, `--wait` exits with a clear degraded error and points users to `1ctl domains check <domain> --probe`.
* **Unknown command errors now include the actual command name**: fixes the malformed `%!q(MISSING)` output and adds a storage/volume hint for legacy command attempts.
* **Global JSON output flags work after subcommands**: common forms such as `1ctl deploy list -o json` and `1ctl domains check example.com --output=json` are normalized before CLI parsing.
* **`logs stream` labels target resolution and stream mode**: output now distinguishes explicit namespace/app targets from deployment-ID resolution, and labels historical replay vs live-follow behavior.

### Domain Diagnostics

* **`domains check` now uses backend domain-status diagnostics**:
  - Shows backend attachment, Kubernetes route attachment, DNS state, TLS state, and optional HTTP reachability.
  - Stale or detached domains now render as `not attached` instead of an empty successful-looking object.
* **`domains setup <domain>` added**:
  - Prints exact DNS record type/name/value when the backend exposes the expected DNS target.
  - Supports JSON output via the global `--output json` contract.

### Deployment And Volume Lifecycle

* **`deploy status` now shows operational deployment details**:
  - App, deployment ID, namespace, URL, image, desired replicas, rollout strategy, env/secret/volume attachment, route/DNS/TLS status, and timestamps.
  - JSON output includes the deployment, workload status, ingress, and domain-status objects.
* **`deploy destroy` now reports cleanup results**:
  - Prints deleted deployment resources and PVC retention/deletion status returned by the backend.
  - JSON output returns the backend deletion result directly.
* **`volumes` command group added**:
  - `1ctl volumes list --deployment-id <id>`
  - `1ctl volumes inspect <volume-id>`
  - `1ctl volumes detach <volume-id>`
  - `1ctl volumes destroy <volume-id>`
  - Human and JSON output make PVC existence, mount state, and destroy policy explicit.

### Tests And Quality

* Added parser tests for trailing `-o/--output` normalization.
* Added command-structure coverage for `domains setup` and `volumes`.
* Fixed integration test fixtures so they use isolated temp profiles and current cleanup API signatures.

## Version 0.8.3 (14-05-2026)

Deploy defaults patch for minimal project configs.

### Bug Fixes

* **`deploy` no longer requires CPU/memory in `satusky.toml`**: `1ctl deploy` now honors the built-in `--cpu 0.5` and `--memory 256Mi` defaults instead of printing help when those fields are omitted from the project config.
  - A minimal config with `[app] name` and `port` can deploy without uncommenting resource defaults.
  - Explicit CLI flags and active `satusky.toml` values still keep the same precedence.

### Tests

* Added regression coverage for deploy help guard behavior with default CPU/memory values.

## Version 0.8.2 (13-05-2026)

Deploy reliability patch for platform-managed apps.

### Bug Fixes

* **Backend-reported DNS readiness before "live" output**: `1ctl deploy` now waits for the control plane's ingress DNS-status endpoint before saying a `*.satusky.com` deployment is live.
  - The CLI carries the ingress ID returned by the deploy flow and polls `/ingresses/{ingress_id}/dns-status`.
  - If DNS is still propagating after the timeout, deploy still succeeds, but the output warns that the app URL is not live yet instead of claiming immediate availability.
  - DNS readiness is now based on backend state instead of the operator workstation's resolver.
* **Multi-arch build output no longer becomes a Kubernetes arch selector**: cloud build results such as `linux/amd64,linux/arm64` now normalize to an empty `target_arch`, avoiding invalid `kubernetes.io/arch` nodeSelector values.
  - Single-arch `amd64`, `arm64`, `linux/amd64`, and `linux/arm64` outputs still map to the expected Kubernetes label values.

### Tests

* Added regression coverage for target-arch normalization.
* Added deploy flow coverage for returning the ingress ID used by DNS readiness polling.

## Version 0.8.1 (12-05-2026)

Internal refactor. No user-visible behaviour change; CLI surface, on-disk file layout, and command exit codes are all identical to v0.8.0.

### Refactor

* **Closes #9** — replace `internal/context` package-level globals (`configDir`, `profileOverride`, `cachedCtx`) with a `*Store` type holding the same state as fields.
  - `Store` is constructed once in package `init()` and exposed as `context.Default()`.
  - All package-level functions (`GetToken`, `SetCurrentNamespace`, `UseProfile`, etc.) are now thin shims around `Default().X()` — the ~80 existing call sites across the codebase keep working unchanged.
  - `SetConfigDir` (the test-only escape hatch that was exported on the public API) is **removed**. Tests now call `context.SetDefault(context.NewTestStore(tempDir))` instead.
  - The race-condition concerns in the original issue are resolved architecturally: each `*Store` carries its own `sync.RWMutex` for cache access; tests that construct their own Store via `NewTestStore` can run in parallel without touching shared state.

### Quality gates

* `task lint` — 0 issues
* `task test` — all packages PASS
* `go test -race ./...` — clean (race detector confirms concurrency safety)
* `gosec ./...` — 0 issues across 66 files
* `task format` / `go vet ./...` — clean

### Migration

None for end users. For contributors:

* Tests that previously called `context.SetConfigDir(dir)` should now call `context.SetDefault(context.NewTestStore(dir))`.
* New test code that wants total isolation can construct a `*Store` via `NewTestStore` and call methods on it directly (`store.GetToken()`) without touching `Default()`.

## Version 0.8.0 (11-05-2026)

Closes 21 of 23 open issues on the repo (#10–#30) plus the in-scope subset of #3. See PR #31 for the full diff.

**Server compatibility:** this release is backward-compatible with the previous API server version. A coordinated server release (`v0.66.0`) ships alongside; the new server is only required to take advantage of the `--zone` wire-format cleanup and admin-controlled signup gating on alternate deployments.

### Breaking Changes

- **Single `1ctl` binary**: the separate `1ctl-dev` variant is retired. Per-environment isolation is now handled by named profiles, not by binary variant. If you previously ran `1ctl-dev`, configure a profile in your `~/.satusky/` directory (`1ctl profile create --url <server-url> <name>`). Existing `~/.satusky-development/` data is not auto-migrated.
- **Memory validator requires `Mi`/`Gi` suffix**: `--memory 512` is now rejected; use `--memory 512Mi`. Bare numbers were being interpreted by Kubernetes as bytes (causing silent OOMKills).
- **`auth login` errors on org-less tokens**: previously wrote a poisoned context silently; now fails at login with a clear message.
- **`org switch` errors on empty namespace**: previously fell back to the org name (an invalid k8s namespace); now fails fast.
- **Implicit owner-machine selection removed**: `1ctl deploy` defaults to managed cloud even when you have registered machines. Pass `--machine <name>` or `--machine-tag <tag>` to target BYOA.
- **`1ctl service` / `1ctl ingress` upsert / `1ctl issuer` hidden from `--help`**: commands still work for scripts; the public surface for these workflows is now `1ctl domains`.

### New commands

- **`1ctl launch`**: interactive wizard. Detects project runtime (Go, Node.js/Bun, Python, Python-Poetry, Rust, Ruby, Java-Maven, Java-Gradle, PHP), suggests CPU/memory/port defaults, writes a minimal `satusky.toml`. `--non-interactive` accepts all defaults.
- **`1ctl domains`** (alias: `domain`): custom-domain management without UUIDs.
  - `1ctl domains add <domain> --app <app>` — auto-picks Let's Encrypt TLS for non-`*.satusky.com` hosts
  - `1ctl domains list`
  - `1ctl domains remove <domain> --app <app> [--yes]` — refuses cross-app removal even when the domain matches
  - `1ctl domains check <domain>` — shows DNS/TLS state from the ingress record
- **`1ctl deploy open`**: opens the deployment's primary URL in the default browser (`open` / `xdg-open` / `cmd /c start`).
- **`1ctl deploy scale --replicas N`**: replica-count shorthand. Refuses to scale HPA/VPA-managed deployments.

### New flags

- **`--name` on `deploy`**: explicit override; precedence is `--name` > `satusky.toml [app] name` > git-remote auto-detect.
- **`--machine-tag <tag>` on `deploy`**: BYOA targeting by Kubernetes node label `satusky.com/<tag>`. The CLI resolves owned-machine IDs client-side via the existing labels API.

### `satusky.toml` v2 schema

Major expansion of the project manifest. Old `[app]` files still parse identically.

- `[app]` adds: `zone`, `organization`, `strategy`, `rolling_max_surge`, `rolling_max_unavailable`, `machine_tag`, `wait_for`.
- `[app]` fixes: `dockerfile` and `replicas` were declared in v1 but silently ignored; they now wire through.
- New sub-sections: `[volume]`, `[hpa]`, `[vpa]`, `[pdb]`, `[multicluster]`. See `1ctl init` for the full template.

Resolution precedence per field: **CLI flag (explicit) > `satusky.toml` > flag `Value:` default**.

### Improvements

- **`profile use` / `profile current`** now show the resolved API URL (full precedence chain) rather than the raw profile field.
- **`deploy get`** no longer panics on untagged images.
- **`deploy list`** gains a `NAME` column as the first column (sourced from `app_label`); `TYPE` column dropped.
- **`WaitForDeployment`** treats unknown statuses as non-terminal — keeps `--wait` forward-compatible with new backend status strings.
- **CleanupManager** now tracks env (auto-cleaned on partial-deploy failure) and ingress (auto-cleaned) and registers volumes for audit logs (manual PVC cleanup still required pending backend DELETE support).
- **`UpsertEnvironment` / `CreateSecret`** stop overriding caller-supplied namespace — `--organization` finally routes resources to the right place.
- **Context loads cached** with `sync.Once`; a typical deploy now reads `~/.satusky/...` once instead of ~30 times.
- **`x-satusky-config` header dropped** from API requests; backend `K8sClientMiddleware` already had a DB fallback in production.
- **Repo cleaned up for open-source release**: alternate-deployment URLs removed from `.goreleaser.yml`, `CLAUDE.md`, `CONTRIBUTING.md`, and the user-journey example docs. Anyone running their own SatuSky deployment configures access via a named profile pointing at their server.

### Tests

12 new test files / suites totalling 50+ new test cases. Notable:

- `TestParseV2Schema_*` (8) — toml v2 every section + v1 backwards compat
- `TestBuildStrategyConfig` — explicit-defaults preservation (issue #27 sub-5)
- `TestCaptureUserSetFlags_NotPoisonedByCSet` — locks down the c.Set/c.IsSet trap that broke `RollingFlagsExplicit` pre-review
- `TestDetectRuntime` — all 9 runtimes + unknown-stack fallback + first-match-wins ordering
- `TestMachineHasTag` — label-match predicate for `--machine-tag`

### Migration

1. Drop `1ctl-dev`. A single `1ctl` binary covers every environment. To target a non-production server, configure a profile once: `1ctl profile create --url <server-url> <name>` then `1ctl profile use <name>`.
2. Run `1ctl deploy` with `--memory <N>Mi` not bare numbers.
3. If you relied on implicit owner-machine selection: pass `--machine-tag <tag>` or `--machine <name>`, or add `machine_tag = "..."` to `satusky.toml`.
4. Existing `~/.satusky/context.json` files load unchanged (the deprecated `user_config_key` field is silently dropped).

### Deferred

- **#9 Store struct refactor** — separate follow-up PR.
- **G-01 streaming logs** — needs backend WS endpoint.
- **F-03 sibling-pod `1ctl run`** — needs backend Job spawn.
- **D-05 table output across all list commands, F-06 env diff, T-04 storage handlers** — separate DX-focused PRs.

### Permanently out (Cloud Run security stance)

- **G-02 SSH/exec into containers**, **F-02 port-forwarding**, **F-01 managed databases**.

### Also bundled (development work between v0.7.3 and the bundle PR)

These commits had merged to the `development` branch between v0.7.3 and the cut of PR #31 but were never tagged for a release. They ship in 0.8.0:

- **`feat: implement 6 CLI gaps`** (5b0a215). `logs stream --config` flag; `init` writes only non-empty fields (cleaner template); new global `--output/-o json` flag for `deploy list/get/status`, `env list`, `secret list`, `machine list`, `token list`; new `--wait/-w` on `deploy` that polls until pods are Running; new `env unset` / `secret unset` for per-key removal (replacing the old wholesale `env delete` / `secret delete`).
- **`feat: arch-aware cloud build routing`** (7e3aadb). The build pipeline now detects the produced image's CPU architecture and the orchestrator filters owner machines whose `CPUArch` doesn't match. The backend sets `nodeSelector: {"kubernetes.io/arch": <arch>}` on the pod spec so cross-arch deploys can't land on incompatible nodes. Also fixes "no existing environment/secret found" on the first `env create` / `secret create` against a fresh deployment.
- **`feat(config): name-based deployment resolution (Fly.io style)`** (3e811b3). Removed `deployment_id` from `satusky.toml` — the app `name` is the identifier; the CLI resolves the deployment via `GET /deployments/namespace/:namespace/app/:appLabel` at command time. Add `internal/commands/resolve.go` as the single resolution helper.
- **`feat(config): org field removed; platform defaults for cpu/memory`** (6d9aea4). `org` no longer in `AppConfig` — the namespace comes from the auth context. `--cpu` / `--memory` get platform defaults (`0.5` / `256Mi`) instead of hard-erroring when neither flag nor toml supplied them.
- **`fix(deploy): DNS-1035 app name validation`** (ddf029d). `validateAppName` rejects names that wouldn't be valid Kubernetes Service names BEFORE any resource is created.
- **`fix+chore: remove analytics/billing/wholesale-delete commands`** (db4cf7a). Removed: `logs stats`, `logs delete`, `audit export`, `credits topup`, `credits invoices`, `credits auto-topup`, `credits notifications` (web-dashboard concerns), `env delete`, `secret delete` (wrong semantics — use `env unset` / `secret unset`). Also fixed two backend-route mismatches in `user permissions` and `token create/state` paths.
- **`fix(domain): delegate domain generation to backend`** (d43986b). Removed client-side domain generation; the backend is the single source of truth for `*.satusky.com` allocation. Avoids drift between CLI guesses and backend reality.
- **`fix(deploy): domain in deploy get -o json + configmap env dedup`** (8f49f04). Closes a JSON-output gap and a duplicate-env-var bug in the env ConfigMap upsert.
- **`chore(cli): remove admin/talos/domain/storage/machine vm for v1`** (f07d3f8). Top-level commands that didn't belong in a user-facing CLI surface for v1. Note: my v0.8.0 work brings `domains` back (different scope — custom-domain attachment, not the legacy purchase flow).
- **`feat: architectural hardening — HTTP safety, auth, deploy reliability`** (2e0809d). Enforces HTTPS for non-localhost API URLs (anti-token-leakage), tightens auth error paths, and tightens deploy retries / cleanup.
- **`feat: add 1ctl-dev build variant for dev backend testing`** (986b938). Note: this commit is **retired in the same release** by commit `0aa7a37` above — the dev binary lived for ~4 weeks on development before being replaced by named profiles. Net effect for end users: dev binary never existed in a tagged release.
- **Examples + user-journey docs** (2bccaaa, ff67f1f, 0415203, 9dd610c, 3d12e1d, f57df86, 2b6bd88, 5eb094f, 5ad215f). 12 user-journey guides under `examples/user-journeys/` covering real-world deployment scenarios, plus a comprehensive `REPORT.md` walking through 64 commands tested.

These commits live in the `development` branch already and will arrive in `main` together with the bundle when the standing `development → main` PR (#6) merges and `v0.8.0` is tagged. See `git log v0.7.3..v0.8.0 --oneline` after the tag is cut for the complete enumeration.

## Version 0.7.3 (16-04-2026)

> **Superseded:** the v0.7.3 dev-binary variant has been retired. See the [Unreleased] section above for the replacement (named profiles).

### New Features

- **Build variant for dev-backend testing**: shipped a second `1ctl` binary variant that baked an alternate API URL via `-ldflags`. Internal testing only; not published to Homebrew.
- **Credential isolation**: the dev variant used a separate config directory so dev and prod tokens didn't clobber each other.

### Improvements

- **Build-time URL overrides**: `defaultAPIURL` and `defaultDockerUploadURL` in `internal/config/config.go` are now `var` (not `const`) so GoReleaser can override them via `-ldflags`. Runtime `SATUSKY_API_URL` / `SATUSKY_DOCKER_API_URL` env vars still win for per-invocation overrides.
- **`--version` output**: now routes through `GetVersionInfo()` so commit hash and build date show consistently.

### Bug Fixes

- **README token URL**: fixed hallucinated `https://cloud.satusky.com/token` → correct path is `https://cloud.satusky.com/<org-id>/token`.

### Known Issues

- **Homebrew formula not refreshed for v0.7.3**: The `HOMEBREW_TAP_TOKEN` returned 401 during publish. Tarballs on the GitHub release are complete; brew users remain on v0.7.2 until the tap token is rotated and the formula re-published. Unrelated to the dev-binary work.

---

## Version 0.7.2 (06-04-2026)

### Bug Fixes

- **Reject `--multicluster` combined with custom domains**: Combining `--multicluster` with a `--domain` value that doesn't end in `.satusky.com` is now rejected at the client side with a friendly error before any backend round trip. Previously the deployment would succeed superficially but the platform's satusky-operator silently blocked replication of the custom-domain ingress to the secondary cluster, leaving the user with broken HA expectations.
  - The check is case-insensitive and tolerates a leading `*.` wildcard.
  - 9 unit test cases added in `internal/commands/deploy_test.go`.
  - The server (v0.47.2) and Control Panel (v0.11.1) enforce the same constraint.

---

## Version 0.7.1 (06-04-2026)

### Bug Fixes

- **Fix `1ctl cluster zones` and `1ctl cluster list`**: Both commands returned a JSON unmarshal error on v0.7.0 because the API client bypassed the shared `apiResponse` wrapper that the backend returns (`{"error": false, "data": [...]}`). Rewrote `internal/api/cluster.go` to follow the same pattern used by all other API calls.
- **Fix `%!s(MISSING)` in cluster command error output**: `internal/commands/cluster.go` called `utils.NewError("...%s", err)` but `NewError(message, err)` takes a message string and an error, not format args. Fixed to use `fmt.Sprintf`.

### Improvements

- **Comprehensive shell completion refresh**: `1ctl completion {bash,zsh,fish,powershell}` now reflects the full, current command inventory:
  - Added `cluster` command with `zones` and `list` subcommands
  - Added `--zone` flag completion on `deploy` and `marketplace deploy` (pulls live zones from `1ctl cluster zones`)
  - Added missing top-level commands: `domain`, `pricing`
  - Added missing subcommand sets: `domain` (11 subs), `credits` (7 subs), `logs` (3 subs), `pricing` (4 subs), `machine vm` (7 subs)
  - Added flag value completions: `--backup-schedule`, `--backup-retention`, `--pdb-type`, `--vpa-mode`, `--pricing-tier`
  - Removed stale `github` command (removed in v0.5.3) and its stale subcommand completions
  - Removed stale `get`/`create`/`upload`/`download` subcommand completions that no longer exist
  - Fixed `machine` subcommands to match actual CLI (`list`, `available`, `vm`, `usage`)
  - Added a maintenance note on `CompletionCommand` reminding contributors to update all four shell templates

---

## Version 0.7.0 (05-04-2026)

### New Features

- **Multi-cluster zone targeting**: New `--zone` flag on `1ctl deploy` to target a specific deployment zone (e.g., `--zone my-bki-1a` to deploy to BKI cluster). When omitted, the backend auto-selects from all available machines.
  - `1ctl deploy --zone my-bki-1a --cpu 2 --memory 1Gi` deploys to BKI cluster
  - `1ctl deploy --multicluster --zone my-kul-1b` deploys to KUL and replicates to other clusters
  - `1ctl deploy --multicluster` deploys to default cluster (KUL) and replicates to all
- **Cluster management commands**: New `1ctl cluster` command group for viewing cluster and zone information:
  - `1ctl cluster zones` lists all available deployment zones with their cluster mappings
  - `1ctl cluster list` shows all enabled clusters with health status, endpoints, and priority

---

## Version 0.6.1 (01-04-2026)

### 🐛 Bug Fixes

- **Remove hardcoded SG region**: Deployments no longer force `Region: "SG"` and `Zone: "sg-sgp-1"`. Previously, this caused 500 errors when no machines existed in the SG region. The region fields are now left empty so the backend calls `GetMonetizedMachines()` and auto-selects from all available machines regardless of region.

---

## Version 0.6.0 (30-03-2026)

### ✨ New Features

- **`--wait-for` flag for dependency readiness**: Declare TCP dependencies that must be reachable before your app starts. The platform injects init containers server-side, eliminating crash-restart loops when dependencies (postgres, redis, etc.) are slow to start.
  - `1ctl deploy --wait-for postgres:5432 --wait-for redis:6379 --cpu 500m --memory 512Mi --image myapp:latest`
  - Supports multiple `--wait-for` flags for multiple dependencies
  - Validates `host:port` format with port range 1–65535
  - Mirrors flyctl's philosophy: declare what you need, platform handles the mechanism

---

## Version 0.5.13 (26-03-2026)

### ✨ New Features

- **`--image` flag for prebuilt images**: Skip local Docker build and push by supplying a prebuilt image reference directly
  - `1ctl deploy --image myregistry.io/myapp:v1.0 --cpu 100m --memory 256Mi`
  - Useful for CI/CD pipelines where images are built externally
  - When `--image` is provided, Dockerfile validation, Docker build, and Docker push steps are all skipped

- **Deployment ID output**: `deploy` now prints the deployment ID after a successful deploy, making it easier to reference in follow-up commands (`deploy status`, `logs`, etc.)

### 🐛 Bug Fixes

- **Deployment status polling**: Fixed handling of Kubernetes-style status values (`True`/`False`/`Unknown`) from the deployment status endpoint — previously only `Ready`/`NotReady` were recognized, causing status checks to hang or misreport
- **NotReady status handling**: `WaitForDeployment` now correctly detects and reports `NotReady` status instead of timing out silently

---

## Version 0.5.12 (16-03-2026)

### 🚀 Distribution

- **Homebrew tap**: `brew install SatuSkyCloud/tap/satuctl` (installs `1ctl` binary)
- **GitHub Action**: `SatuSkyCloud/setup-1ctl@v1` for CI/CD workflows
- **Install script**: `curl -sSL .../install.sh | bash` for quick installs
- **GoReleaser auto-publish**: Homebrew formula auto-updated on every release
- Simplified README installation and GitHub Actions sections
- Formula named `satuctl` because Homebrew can't handle names starting with a digit

---

## Version 0.5.11 (16-03-2026)

### 🔧 Fixes

- Fixed Homebrew formula class name (Ruby class can't start with a digit)

---

## Version 0.5.10 (16-03-2026)

### 🚀 Distribution (initial)

- Added Homebrew formula, GitHub Action, and install script
- GoReleaser brews config for auto-publish (class name fix pending)

---

## Version 0.5.9 (16-03-2026)

### 🔧 Improvements

- Internal maintenance release

---

## Version 0.5.8 (15-03-2026)

### 🐛 Bug Fixes

- **`org team list`**: Fix JSON field mapping — was showing blank Name/Email and zero UUID
- **`token list`**: Fix JSON field mapping — ID showed as zero UUID, status always "Disabled"
- **`user me`**: Fix endpoint path (`/auth/me` → `/users/profile`) and response struct
- **`notifications list`**: Handle paginated wrapper response, fix field names (`title` → `subject`)
- **`audit list`**: Handle paginated wrapper response, fix field names (`user_email` → `actor_email`)
- **`machine list`**: Fixed machine `owner_id` in prod DB (was nil UUID)

### 🔧 Requires

- Backend v0.44.4+ (fixes credit route parameter name mismatch)

---

## Version 0.5.7 (14-03-2026)

### 🐛 Bug Fixes

- **Fix CLI authentication**: Send `x-satusky-api-key` header in login requests. Backend's `InternalAccessMiddleware` (deployed in v0.44.0) requires this header for remote CLI access. Without it, `1ctl auth login` fails with 401.

---

## Version 0.5.6 (13-03-2026)

### 🔒 Security

- **Safe integer conversions**: All CLI flag value conversions (`int` → `int32`) now use `SafeInt32()` to prevent potential integer overflow (gosec G115)

### 🔧 Improvements

- Includes all features from v0.5.5 (PDB/HPA/VPA CLI flags)

---

## Version 0.5.5 (12-03-2026)

### ✨ New Features

- **PDB CLI Flags**: Configure PodDisruptionBudgets from the CLI
  - `--pdb` — Enable PDB (auto-enabled when replicas > 1)
  - `--pdb-type` — Strategy: `auto` (default), `fixed`, or `percent`
  - `--pdb-min-available` — Minimum available pods (for type=fixed)
  - `--pdb-percent` — Minimum available percentage (for type=percent)

- **HPA CLI Flags**: Configure HorizontalPodAutoscalers from the CLI
  - `--hpa` — Enable HPA
  - `--hpa-min-replicas` — Minimum replicas (default: 1)
  - `--hpa-max-replicas` — Maximum replicas (default: 10)
  - `--hpa-cpu-target` — Target CPU utilization % (default: 80)
  - `--hpa-memory-target` — Target memory utilization % (0 = disabled)

- **VPA CLI Flags**: Configure VerticalPodAutoscalers from the CLI
  - `--vpa` — Enable VPA
  - `--vpa-mode` — Update mode: `Off` (default), `Initial`, or `Auto`
  - `--vpa-min-cpu`, `--vpa-max-cpu` — CPU resource bounds
  - `--vpa-min-memory`, `--vpa-max-memory` — Memory resource bounds

- **Replica Count Override**: `--replicas` flag to set replica count manually instead of deriving from machine count

### 🔧 Improvements

- **Smart PDB Auto-Enable**: PDB automatically enabled when replicas > 1, even without `--pdb` flag
- **Validation**: HPA + VPA with mode `Auto` rejected (resource scaling conflict), HPA min/max bounds checked, PDB percent range validated (1-100)

### 📋 New Flags Summary

| Flag | Default | Description |
|------|---------|-------------|
| `--replicas` | auto | Manual replica count override |
| `--pdb` | false | Enable PodDisruptionBudget |
| `--pdb-type` | auto | PDB strategy (auto/fixed/percent) |
| `--hpa` | false | Enable HorizontalPodAutoscaler |
| `--hpa-min-replicas` | 1 | HPA minimum replicas |
| `--hpa-max-replicas` | 10 | HPA maximum replicas |
| `--hpa-cpu-target` | 80 | Target CPU % |
| `--vpa` | false | Enable VerticalPodAutoscaler |
| `--vpa-mode` | Off | VPA mode (Off/Initial/Auto) |

### 📚 New Command Usage

```bash
# Deploy with HPA auto-scaling
1ctl deploy --cpu 2 --memory 1Gi --hpa --hpa-max-replicas 5

# Deploy with VPA recommendations (read-only mode)
1ctl deploy --cpu 2 --memory 1Gi --vpa --vpa-mode Off

# Deploy with PDB for high availability
1ctl deploy --cpu 2 --memory 1Gi --replicas 3 --pdb --pdb-type percent --pdb-percent 60

# Combined: HPA + VPA in Off mode (recommendations only)
1ctl deploy --cpu 2 --memory 1Gi --hpa --vpa --vpa-mode Off
```

---

## Version 0.5.4 (12-03-2026)

### ✨ New Features

- **`domain purchase-status`**: New subcommand to poll the status of a pending domain purchase intent
- **`domain contact`**: New subcommand to view saved contact info from the last domain purchase

### 🔧 Improvements

- **Domain purchase flow**: `domain purchase` now initiates a Stripe Checkout session — returns a payment URL and intent ID instead of purchasing directly. Complete payment in browser, then use `domain purchase-status <intent-id>` to confirm.

---

## Version 0.5.3 (12-03-2026)

### 🔧 Improvements

- **GitHub integration removed**: `github` command removed — GitHub deployment feature is discontinued
- **`secret delete`**: Added missing `secret delete --secret-id` subcommand
- **`issuer delete`**: Added missing `issuer delete --issuer-id` subcommand
- **Ingress validation**: `--service-id` now gives a clear error when omitted instead of a confusing UUID parse error

### 🔒 Security

- Fixed gosec G204 false positive in Docker `SaveImage` (correct `// #nosec G204` directive)

---

## Version 0.5.2 (12-03-2026)

### ✨ New Features

- **Mac VM Agent Commands**: Full lifecycle control for Mac mini machines via the Mac agent
  - `machine vm status` — Show current VM state
  - `machine vm start/stop/reboot` — Power control commands
  - `machine vm stop --force` — Force stop with optional grace period
  - `machine vm resize --cpu N --memory N` — Resize VM resources
  - `machine vm apply-config --config-file PATH` — Apply Talos configuration (base64 encoded)
  - `machine vm console [--enable|--disable]` — Toggle console streaming

- **Domain Management**: Full lifecycle for external domain registration and DNS via OpenProvider
  - `domain list/get/create/delete/verify` — Domain lifecycle management
  - `domain check` — Check domain availability
  - `domain search` — Search available domains
  - `domain purchase` — Purchase a domain
  - `domain dns list/create/update/delete` — DNS record management

- **Machine Usage Tracking**: View and calculate usage costs for deployed machines
  - `machine usage list` — List all usage records for current user
  - `machine usage get --usage-id <id>` — Get usage record details
  - `machine usage cost --usage-id <id>` — Calculate cost for a usage record

- **Pricing Configuration**: Browse platform pricing information
  - `pricing list` — List all pricing configurations
  - `pricing get --id <id>` — Get specific pricing config
  - `pricing lookup --region <r> --type <t> --sla <s>` — Look up pricing by region/type/SLA
  - `pricing calculate --machine-ref-id <id> --machine-id <id>` — Calculate machine cost

- **Billing Settings**: Manage auto top-up and notification preferences
  - `credits auto-topup get` — View current auto top-up settings
  - `credits auto-topup set --enabled [--threshold N] [--amount N]` — Configure auto top-up
  - `credits notifications get` — View notification preferences
  - `credits notifications set --low-balance [--email] [--push] [--threshold N]` — Configure notifications

- **Live Log Streaming**: Real-time log streaming via WebSocket
  - `logs stream --deployment-id <id>` — Stream logs using deployment ID
  - `logs stream --namespace <ns> --app <label>` — Stream logs using namespace + app label
  - `logs stream --batch-size N` — Control log lines per batch

### 🔧 Technical Improvements

- **Backend CLI Route Expansion**: Added machine usage, pricing, and billing settings routes to CLI API
- **WebSocket Log Streaming**: Direct WebSocket connection replacing Loki log querying
- **Mac VM Agent Integration**: `POST /machines/:machineId/command` now exposed via CLI routes
- **Machine Model Enhancement**: Added `VMState` and `ConnectionMode` fields to Machine struct
- **New `gorilla/websocket` dependency**: WebSocket client for live log streaming

### 📋 New Commands Summary

| Category | Commands Added |
|----------|---------------|
| Machine VM | 7 subcommands |
| Domain | 9 subcommands + 4 DNS subcommands |
| Machine Usage | 3 subcommands |
| Pricing | 4 subcommands |
| Billing Settings | 4 subcommands |
| Logs Streaming | 1 subcommand |

---

## Version 0.5.1 (13-01-2026)

### ✨ New Features

- **Resource Exhausted Error Handling**: Enhanced error handling for resource quota exceeded scenarios
  - Beautiful formatted error display showing current tier limits
  - Clear guidance on which resources are exhausted (CPU, Memory, Pods, etc.)
  - Automatic tier upgrade suggestions when applicable
  - Support for displaying next tier limits and requirements

- **Tier Info Display**: Added tier information to credits commands
  - `credits balance` now shows current tier and limits
  - Display of highest achieved tier (peak tier)
  - Credits required to reach next tier
  - Current resource limits per tier

### 🔧 Technical Improvements

- **Resource Error Utilities**: New `internal/utils/resource_error.go` module
  - `ParseResourceExhaustedError()` - Parse API error responses for resource exhaustion
  - `FormatResourceExhaustedError()` - Beautiful CLI formatting for resource errors
  - Comprehensive test coverage with `resource_error_test.go`

- **Deploy Command Enhancement**: Improved error handling during deployment
  - Detects resource exhausted errors from API
  - Displays actionable upgrade guidance
  - Shows current vs required resources

- **Credits API Integration**: Enhanced credits balance endpoint integration
  - Added `TierInfo` struct with tier details
  - Support for tier limits display
  - Upgrade path information

---

## Version 0.5.0 (09-01-2026)

### ✨ New Features

- **Credits & Billing Management**: Complete billing and credits integration
  - `credits balance` - View organization credit balance
  - `credits transactions` - View transaction history
  - `credits usage` - View machine usage and costs
  - `credits topup` - Initiate credit top-up via Stripe
  - `credits invoices` - Manage invoices (list, get, download PDF, generate)

- **Storage Management (S3)**: Full S3-compatible object storage support
  - `storage list/get/create/delete` - Manage storage configurations
  - `storage buckets` - Bucket management operations
  - `storage files/upload/download` - File operations
  - `storage presign` - Generate presigned URLs
  - `storage usage` - View storage usage statistics

- **Logs Command**: Deployment log viewing and streaming
  - `logs --deployment-id` - View stored deployment logs
  - `logs --follow` - Stream logs in real-time (WebSocket)
  - `logs --stats` - View log statistics
  - `logs --tail` - Limit number of lines

- **GitHub Integration**: Complete GitHub OAuth and repository management
  - `github status` - Check GitHub connection status
  - `github connect/disconnect` - Manage GitHub account connection
  - `github repos` - List, sync, and get repository details
  - `github installation` - Manage GitHub App installation

- **Notifications**: In-app notification management
  - `notifications list` - List notifications with filtering
  - `notifications count` - Get unread notification count
  - `notifications read` - Mark notifications as read
  - `notifications delete` - Delete notifications

- **Marketplace**: Browse and deploy pre-configured applications
  - `marketplace list` - Browse available apps
  - `marketplace get` - Get app details
  - `marketplace deploy` - Deploy available marketplace apps

- **User Profile Management**: Personal account management
  - `user me` - View current user profile
  - `user update` - Update profile (name, email)
  - `user password` - Change password (interactive)
  - `user permissions` - View role and permissions
  - `user sessions revoke` - Revoke all sessions

- **API Token Management**: Manage API tokens programmatically
  - `token list` - List all API tokens
  - `token create` - Create new tokens with expiry
  - `token get` - Get token details
  - `token enable/disable` - Toggle token state
  - `token delete` - Delete tokens

- **Audit Logs**: View organization audit trails
  - `audit list` - List audit logs with filtering
  - `audit get` - Get audit log details
  - `audit export` - Export logs to JSON/CSV

- **Talos Configuration**: Talos Linux machine configuration
  - `talos generate` - Generate Talos configuration
  - `talos apply` - Apply configuration to machines
  - `talos history` - View configuration history
  - `talos network` - View machine network info

- **Admin Operations**: Super-admin management tools
  - `admin usage` - Manage machine usage records
  - `admin credits` - Add/refund organization credits
  - `admin namespaces` - List all Kubernetes namespaces
  - `admin cluster-roles` - List cluster roles
  - `admin cleanup` - Cleanup resources by label

### 🔄 Enhanced Commands

- **Organization Command Enhancements**
  - `org list` - List all user organizations
  - `org create` - Create new organizations
  - `org delete` - Delete organizations
  - `org team list` - List team members
  - `org team add` - Add team members with role
  - `org team role` - Update member roles
  - `org team remove` - Remove team members
  - Enhanced `org switch` with `--org-name` support

### 🔧 Technical Improvements

- **Backend Route Expansion**: Added 70+ new CLI routes to backend
  - Full DI pattern implementation for CLI controllers
  - Split controllers for better separation of concerns
  - Enhanced authentication middleware

- **API Client Architecture**: Modular API client files
  - `api/credits.go` - Credits and billing operations
  - `api/storage.go` - S3 storage operations
  - `api/logs.go` - Log operations
  - `api/github.go` - GitHub integration
  - `api/notifications.go` - Notification operations
  - `api/marketplace.go` - Marketplace operations
  - `api/audit.go` - Audit log operations
  - `api/talos.go` - Talos configuration
  - `api/admin.go` - Admin operations
  - `api/user.go` - User profile operations
  - `api/token.go` - API token operations
  - `api/org.go` - Organization and team management

- **Command Structure**: 11 new command files with consistent patterns
  - Beautiful output formatting with status lines, headers, dividers
  - Comprehensive error handling
  - Flag validation and help text

### 📚 Documentation

- Updated README.md with all new commands and examples
- Added usage examples for:
  - Credits & billing operations
  - Storage management
  - Log streaming
  - GitHub integration
  - Marketplace deployment
  - Team management
  - API token management
  - Admin operations

### 📋 New Commands Summary

| Category | Commands Added |
|----------|---------------|
| Credits | 9 subcommands |
| Storage | 12 subcommands |
| Logs | 1 command with 4 flags |
| GitHub | 10 subcommands |
| Notifications | 5 subcommands |
| Marketplace | 3 subcommands |
| User | 5 subcommands |
| Token | 6 subcommands |
| Audit | 3 subcommands |
| Talos | 4 subcommands |
| Admin | 8 subcommands |
| Org (enhanced) | 7 new subcommands |

---

## Version 0.4.0 (18-12-2025)

### ✨ New Features

- **Multi-Cluster Deployment**: Deploy applications across multiple Kubernetes clusters for high availability
  - New `--multicluster` flag to enable multi-cluster replication
  - New `--multicluster-mode` flag to choose deployment strategy:
    - `active-active`: Both clusters serve traffic simultaneously with geo-routing (ideal for stateless apps)
    - `active-passive`: Primary serves traffic, secondary is standby with automatic failover (ideal for stateful apps)
  - New `--backup-schedule` flag to configure backup frequency: `hourly`, `daily`, `weekly`
  - New `--backup-retention` flag to configure backup retention: `24h`, `72h`, `168h`, `720h`

### 🔄 API Enhancements

- **MulticlusterConfig Model**: Added new configuration model for multi-cluster deployments

  - `Enabled`: Toggle multi-cluster replication
  - `Mode`: Active-Active or Active-Passive deployment strategy
  - `BackupEnabled`: Enable Velero backups for data protection
  - `BackupSchedule`: Cron-based backup scheduling
  - `BackupRetention`: Duration-based backup retention
  - `FailoverEnabled`: Automatic failover on primary cluster failure
  - `RestoreOnFailover`: Automatic restore from backup on failover

- **Deployment Model Update**: Extended `Deployment` struct with `MulticlusterConfig` field

### 🔧 Technical Improvements

- **Orchestrator Enhancement**: Updated deployment orchestration to build and send multi-cluster configuration

  - Automatic cron schedule conversion from friendly names (hourly/daily/weekly)
  - Smart defaults: Active-passive mode automatically enables backup, failover, and restore-on-failover
  - Seamless integration with existing deployment workflow

- **DeploymentOptions Update**: Added multi-cluster fields to deployment options struct
  - `MulticlusterEnabled`: Enable/disable multi-cluster
  - `MulticlusterMode`: Deployment strategy selection
  - `BackupSchedule`: User-friendly schedule selection
  - `BackupRetention`: Retention duration

### 📚 New Command Usage

```bash
# Deploy with multi-cluster enabled (active-passive with daily backups, 7-day retention)
1ctl deploy --cpu 100m --memory 256Mi --multicluster

# Deploy with active-active mode (geo-routing, no backups)
1ctl deploy --cpu 100m --memory 256Mi --multicluster --multicluster-mode active-active

# Deploy with custom backup configuration
1ctl deploy --cpu 100m --memory 256Mi --multicluster \
  --multicluster-mode active-passive \
  --backup-schedule hourly \
  --backup-retention 72h

# Full example with all options
1ctl deploy --cpu 500m --memory 1Gi \
  --machine my-machine-1 --machine my-machine-2 \
  --env DATABASE_URL=postgres://... \
  --multicluster \
  --multicluster-mode active-passive \
  --backup-schedule daily \
  --backup-retention 168h
```

### 📋 Multi-Cluster Configuration Reference

| Flag                  | Default          | Description                            |
| --------------------- | ---------------- | -------------------------------------- |
| `--multicluster`      | `false`          | Enable multi-cluster deployment        |
| `--multicluster-mode` | `active-passive` | Deployment strategy                    |
| `--backup-schedule`   | `daily`          | Backup frequency (hourly/daily/weekly) |
| `--backup-retention`  | `168h`           | Backup retention period                |

### Backup Schedule Mapping

| Schedule | Cron Expression | Description              |
| -------- | --------------- | ------------------------ |
| `hourly` | `0 * * * *`     | Every hour               |
| `daily`  | `0 0 * * *`     | Daily at midnight UTC    |
| `weekly` | `0 18 * * 6`    | Weekly (Sunday 2 AM MYT) |

### Retention Options

| Value  | Duration | Use Case                        |
| ------ | -------- | ------------------------------- |
| `24h`  | 1 Day    | Quick recovery, minimal storage |
| `72h`  | 3 Days   | Short-term retention            |
| `168h` | 7 Days   | Recommended for most apps       |
| `720h` | 30 Days  | Long-term retention             |

### 🔒 Security

- Multi-cluster configuration securely transmitted via existing API authentication
- Backup and failover operations handled by operator with proper RBAC
- Cloudflare Load Balancer hostname auto-generated by backend

---

## Version 0.3.0 (30-09-2025)

### ✨ New Features

- **Multi-Organization Support**: Full support for users belonging to multiple organizations
  - New `org current` command to view current organization context
  - New `org switch` command to switch between organizations
  - Enhanced `auth status` command to display organization ID and namespace
  - Organization context automatically saved and restored across sessions

### 🔄 API Enhancements

- **Multi-Tenant Authentication**: Updated authentication flow to support multi-tenant backend

  - Login now returns and stores complete organization information (ID, name, namespace)
  - Token validation includes organization context
  - All API calls properly scoped to user's current organization
  - Fixed `/api-tokens/list` endpoint to include organization ID parameter

- **Backend Compatibility**: Updated all endpoints to work with multi-tenant backend
  - Fixed `TokenValidate` model types (UUID → string) to match backend response
  - Added `GetUserProfile` API function for retrieving user organization details
  - Simplified login flow to use backend-provided organization data
  - Updated issuer endpoint to use upsert pattern (`/issuers/upsert`)

### 🔧 Technical Improvements

- **Enhanced Context Management**: Improved CLI context storage

  - Added `CurrentOrgID` and `CurrentOrgName` fields to context
  - New helper functions: `GetCurrentOrgID()`, `SetCurrentOrgID()`, `GetCurrentOrgName()`, `SetCurrentOrgName()`
  - New combined setter: `SetCurrentOrganization()` for atomic updates
  - Maintains backward compatibility with existing context files

- **Improved Organization Visibility**: Better user experience for multi-org environments

  - Auth status now shows: Email, Organization, Organization ID, Namespace, Token expiry
  - Deploy command properly uses current organization context by default
  - `--organization` flag allows deploying to specific organization/namespace

- **Comprehensive Test Coverage**: Added tests for all new features
  - 3 new test cases for organization context operations
  - 3 new test cases for org command structure
  - All tests passing with 100% coverage of new code
  - Updated existing tests to accommodate new fields

### 🛠️ Breaking Changes

- **TokenValidate Model Changes**: ID fields changed from `uuid.UUID` to `string` type
  - Affects: `UserID`, `TokenID`, `OrganizationID`
  - Added new fields: `Token`, `Namespace`, `Message`
  - Ensures compatibility with backend multi-tenant implementation

### 📚 New Commands

```bash
# View current organization
1ctl org current

# Switch to different organization
1ctl org switch --org-id <organization-id>

# Enhanced auth status
1ctl auth status
```

### 🔒 Security

- All operations properly scoped to user's organization
- Context file maintains secure 0600 permissions
- Organization switching validates user access

## Version 0.2.2 (08-08-2025)

### ✨ New Features

- **Enhanced Docker Image Upload**: Added support for large Docker image uploads (>500MB and <8GB)

### 🔄 API Enhancements

- **Docker Upload Infrastructure**: Migrated Docker image uploads to dedicated service
  - Previous: `/docker/images/upload` endpoint on main API
  - New: Direct upload to specialized Docker upload service
  - Optimized for handling large binary transfers
  - Supports file sizes from 500MB to 8GB

## Version 0.2.1 (20-06-2025)

### 🐛 Bug Fixes

- **Fixed ingress domain management**: Resolved issue where ingress upsert operations were generating new domains instead of reusing existing ones
  - Enhanced `upsertIngress` function to check for existing ingresses by deployment ID before creating new ones
  - Added proper existing domain name reuse logic to prevent unnecessary domain generation
  - Fixed Kubernetes error "ingress not found" by properly identifying and updating existing ingress resources
  - Improved ingress update flow to use existing domain names and preserve ingress IDs
  - Fixed ingress upsert response parsing to correctly handle backend's string response containing only the ingress ID

### 🔧 Technical Improvements

- **Enhanced Ingress API**: Added `GetIngressByDeploymentID` function to retrieve existing ingresses

  - Leverages existing backend route `/ingresses/deploymentId/:deploymentId`
  - Enables proper lookup of existing ingress resources during deployment updates
  - Simplifies client-side logic by leveraging backend's existing upsert capabilities

- **Improved Deployment Orchestration**: Enhanced ingress handling in deployment process
  - Better separation between new ingress creation and existing ingress updates
  - Consistent domain name handling across deployment scenarios
  - Improved logging and error messaging for ingress operations
  - Returns domain name from backend response to ensure consistency

### 🔄 API Enhancements

- **Ingress Management**: Streamlined ingress upsert operations to work seamlessly with backend logic
  - Client now properly leverages backend's existing ingress detection by namespace and app label
  - Reduced client-side complexity by relying on backend's robust upsert implementation
  - Enhanced error handling and response processing for ingress operations
  - Updated `UpsertIngress` to correctly unmarshal string ingress ID response from backend

## Version 0.2.0 (19-06-2025)

### ✨ Enhanced Command Structure

- **Simplified Deploy Command**: Removed `deploy create` subcommand and moved deployment flags directly to main `deploy` command

  - New usage: `1ctl deploy --cpu 100m --memory 20Mi --env HELLO=BYE --env SAY=WHAT`
  - Subcommands `list`, `get`, and `status` remain available
  - Enhanced validation with clear error messages for required flags

- **Simplified Service Command**: Removed `service create` subcommand and moved service flags directly to main `service` command

  - New usage: `1ctl service --deployment-id=123 --name=myservice --port=8080 --namespace=myorg`
  - Subcommands `list` and `delete` remain available
  - Required flags: `--deployment-id`, `--name`, `--port`

- **Simplified Ingress Command**: Removed `ingress create` subcommand and moved ingress flags directly to main `ingress` command
  - New usage: `1ctl ingress --deployment-id=123 --service-id=456 --app-label=myapp --namespace=myorg --domain=example.com`
  - Subcommands `list` and `delete` remain available
  - Required flags: `--deployment-id`, `--domain`, `--app-label`, `--namespace`

### 🔄 API Enhancements

- **Upsert Endpoints Migration**: Updated all resource creation to use upsert endpoints for idempotent operations

  - **Deployment**: `POST /deployments/upsert/:namespace/:appLabel` (namespace = organization, appLabel = app name)
  - **Service**: `POST /services/upsert/:namespace/:serviceName` (namespace = organization, serviceName = app name)
  - **Ingress**: `POST /ingresses/upsert/:namespace/:appLabel` (namespace = organization, appLabel = app name)

- **API Client Improvements**: Replaced create functions with upsert functions
  - `CreateDeployment` → `UpsertDeployment`
  - `CreateService` → `UpsertService`
  - `CreateIngress` → `UpsertIngress`
  - Maintained same payload structure for backward compatibility

### 🔧 Technical Improvements

- **Enhanced User Experience**: Streamlined command syntax eliminates unnecessary subcommand nesting

  - Direct flag access from main commands improves CLI ergonomics
  - Consistent command patterns across deploy, service, and ingress resources
  - Maintained backward compatibility for list/delete subcommands

- **Comprehensive Test Updates**: Updated all test suites to reflect new command structure

  - Mock API functions updated to use upsert patterns
  - Integration tests migrated to new endpoint structure
  - Command tests updated with new handler functions
  - Maintained test coverage across all functionality

- **Shell Completion Updates**: Updated all shell completion scripts for new command structure

  - **Bash**: Removed obsolete "create" subcommands, updated flag completions
  - **Zsh**: Enhanced completion with new command patterns
  - **Fish**: Updated subcommand and flag completion logic
  - **PowerShell**: Removed deprecated creation commands from completions

- **Deployment Orchestrator**: Updated orchestration logic to use upsert operations

  - Service creation now uses `UpsertService` for idempotent operations
  - Ingress creation now uses `UpsertIngress` for consistent updates
  - Dependency handling updated with new upsert patterns
  - Improved error messages with operation context

- **Enhanced Image Upload Reliability**: Added retry mechanism for Docker image uploads

  - Automatic retry up to 3 attempts on upload failures
  - Exponential backoff strategy (2, 4, 8 seconds between retries)
  - Clear progress indication and error reporting for each attempt
  - Improved resilience against temporary network issues or server errors

- **Enhanced Docker Validation**: Significantly improved Dockerfile validation to support modern Docker features
  - **Multistage Build Support**: Now properly validates `FROM image AS stage_name` syntax
  - **Line Continuation Handling**: Fixed parsing of multi-line commands using backslash (`\`) continuations
  - **Enhanced Image Name Validation**: Updated regex patterns to support registry URLs, namespaces, and case-insensitive matching
  - **COPY --from Syntax**: Added proper validation for `COPY --from=stage_name` commands in multistage builds
  - **Stage Name Validation**: Validates stage names allow alphanumeric characters, underscores, and hyphens
  - **Comprehensive Test Coverage**: Added extensive test cases for all multistage build scenarios

### 🛠️ Breaking Changes

- **Command Structure**: Removed `create` subcommands from `deploy`, `service`, and `ingress` commands
  - Old: `1ctl deploy create --cpu 100m --memory 20Mi`
  - New: `1ctl deploy --cpu 100m --memory 20Mi`
  - Old: `1ctl service create --deployment-id=123 --name=myservice --port=8080`
  - New: `1ctl service --deployment-id=123 --name=myservice --port=8080`
  - Old: `1ctl ingress create --deployment-id=123 --domain=example.com`
  - New: `1ctl ingress --deployment-id=123 --domain=example.com --app-label=myapp --namespace=myorg`

## Version 0.1.8 (17-06-2025)

### ✨ New Features

- **Machine Marketplace Discovery**: Added `machine available` command to browse and filter available machines for rent
  - Comprehensive filtering options: `--region`, `--zone`, `--min-cpu`, `--min-memory`, `--gpu`, `--recommended`, `--pricing-tier`
  - Enhanced display with pricing information, performance metrics, and recommendation indicators
  - Real-time availability status and resource specifications

### 🔧 Technical Improvements

- **Updated Machine Model**: Synchronized frontend Machine model with enhanced backend structure

  - Changed `MachineID` from `uuid.UUID` to `string` type
  - Added new fields: `ID`, `Status`, `LastHealthCheck`, `Recommended`, `ResourceScore`
  - Added performance metrics: `CPUUsagePercent`, `MemoryUsagePercent`, `StorageUsagePercent`, `NetworkUsageGbps`
  - Added hardware features: `HasGPU`, `HasHDD`, `HasNVME`, `NodeType`
  - Added pricing information: `PricingTier`, `HourlyCost`
  - Added reliability metrics: `UptimePercent`, `ResponseTimeMs`, `NetworkMetricsType`

- **Enhanced Hostname Mapping**: Updated deployment logic to use machine IDs instead of machine names

  - Both manual machine selection (`--machine` flag) and automatic selection now use machine IDs
  - Improved deduplication logic based on unique machine IDs
  - Ensures consistent backend integration with machine ID-based deployments

- **Improved Machine Information Display**: Enhanced machine listing with additional useful information
  - Added Status, Node Type, Pricing Tier, and Hourly Cost to machine details
  - Added conditional display of Resource Score and Uptime percentage
  - Separate optimized display format for available machines marketplace

### 🛠️ API Enhancements

- Added `GetAvailableMachines()` API function for fetching monetized machines
- Updated `MachineIDs` struct to use string array instead of UUID array

## Version 0.1.7 (12-06-2025)

### 🐛 Bug Fixes

- **Fixed hostname deduplication for monetized machines**: When multiple machines share the same hostname (e.g., "1"), the system now properly preserves the original hostname instead of incrementing it (e.g., "1" stays "1" instead of becoming "2")
  - Added hostname deduplication logic for owner's machines in automatic selection
  - Added hostname deduplication logic for manually specified machines via `--machine` flag
  - Ensures consistent hostname behavior across both user-owned and monetized machine deployments

### 🔧 Technical Improvements

- **Enhanced versioning system**: Fixed automatic version detection in build process
  - Updated `Taskfile.yml` to automatically detect version from Git tags instead of using hardcoded default
  - Added `task version` command to easily check current version information
  - Version now correctly reflects Git state with format like `v0.1.6-3-g94b0eb5` for commits ahead of tags
  - Improved build-time version injection with commit hash and build date

## Version 0.1.6 (22-03-2025)

### 🔧 Technical Improvements

- Version number fix only, no functional changes

## Version 0.1.5 (22-03-2025)

### 🔧 Technical Improvements

- Updated API endpoints for better resource management:
  - Fix secret and environment creation endpoints from `/create` to `upsert`
- Enforced minimum replica count for deployments (monetized).

## Version 0.1.4 (18-03-2025)

### 🔧 Technical Improvements

- Improved machine allocation system:
  - Automatic machine assignment if no specific hostnames provided
  - System now intelligently selects the most cost-effective machine based on resource requirements
- Enhanced hostname selection logic:
  - Prioritizes user-owned machines first
  - Falls back to monetized machines with automatic selection
  - Improved error handling for machine allocation

## Version 0.1.3 (17-01-2025)

### 🔧 Technical Improvements

- Introduced centralized error handling with `utils.NewError`
- Standardized error formatting across the codebase
- Improved error messages with better context and readability
- Added consistent error wrapping pattern
- Enhanced error handling in cleanup operations

## Version 0.1.2 (13-01-2025)

### 🔧 Technical Improvements

- Updated registry URL to use the new registry

## Version 0.1.1 (04-01-2025)

### 🔒 Security Improvements

- Added safe integer conversion handling to prevent overflows in port and replica configurations
- Enhanced path validation for file operations to prevent directory traversal attacks
- Improved Docker build input validation with tag format checking
- Implemented secure file permission handling (0750 for directories, 0600 for files)
- Added protection against command injection in Docker build operations
- Better error handling in cleanup operations for test utilities

### 🔧 Technical Improvements

- Introduced `SafeInt32` utility function for safe integer conversions
- Added path validation functions in Docker and context operations
- Enhanced error handling in file operations
- Improved input validation for Docker build options

## Version 0.1.0 (31-12-2024)

### 🎉 Genesis Release

First public release of the Satusky CLI (1ctl) with core functionality for managing containerized applications on Satusky Cloud Platform.

### ✨ Features

#### Authentication

- Login with API token support
- Automatic token management and validation
- Session status checking
- Secure logout functionality

#### Machine Management

- List and view machine details

#### Deployment Management

- Create new deployments with customizable resources
- List and view deployment details
- Support for multiple deployment environments
- Real-time deployment status tracking with progress indicators
- Automatic Dockerfile detection and validation

#### Container Management

- Automated Docker image building
- Secure registry authentication
- Support for custom Dockerfiles
- Automatic image versioning and tagging

#### Resource Configuration

- CPU and memory allocation management
- Environment variables management
- Volume management for persistent storage
- Custom domain configuration
- Service port configuration

#### Service Management

- Create and configure services
- Automatic service discovery
- Port mapping and exposure

#### Networking

- Ingress configuration and management
- Custom domain support
- SSL/TLS certificate management
- Domain validation and verification

### 🔧 Technical Improvements

- Color-coded CLI output for better user experience
- Progress spinners for long-running operations
- Structured error handling and user feedback
- Comprehensive input validation
- Secure credential management

### 📚 Documentation

- Basic usage documentation
- Command reference
- Installation instructions
- Resource limits documentation

### 🔒 Security

- Secure token storage
- Encrypted communication
- Input sanitization and validation

### 🐛 Known Issues

- Broken CI (both unit and integration tests are not completed yet)
- Darwin 386 builds are not supported

### 📋 Requirements

- Go 1.21 or higher
- Docker installed and running
- Verified Satusky Control Panel account

For detailed documentation, visit [https://docs.satusky.com/1ctl](https://docs.satusky.com/1ctl)
