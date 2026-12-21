<h1><picture><source media="(prefers-color-scheme: dark)" srcset="./docs/brand/scoring-stage-wordmark-dark.svg"><img alt="Scoring Stage" src="./docs/brand/scoring-stage-wordmark-light.svg"></picture></h1>

A controlled space for AI ensembles to perform and record without unwanted outside noise.

**Explore the suite**

<p>
<a href="https://github.com/jystringfellow/kapellmeister"><picture><source media="(prefers-color-scheme: dark)" srcset="./docs/brand/kapellmeister-badge-dark.svg"><img alt="Kapellmeister" src="./docs/brand/kapellmeister-badge-light.svg"></picture></a>
<a href="https://github.com/jystringfellow/scoring-stage"><picture><source media="(prefers-color-scheme: dark)" srcset="./docs/brand/scoring-stage-badge-dark.svg"><img alt="Scoring Stage" src="./docs/brand/scoring-stage-badge-light.svg"></picture></a>
<a href="https://github.com/jystringfellow/metronome"><picture><source media="(prefers-color-scheme: dark)" srcset="./docs/brand/metronome-badge-dark.svg"><img alt="Metronome" src="./docs/brand/metronome-badge-light.svg"></picture></a>
</p>

`stage` runs coding agents (Claude Code, Codex, Copilot CLI, Antigravity, and anything else packaged as a kit) in
[Docker Sandboxes](https://docs.docker.com/ai/sandboxes/) microVMs with every permission prompt off. The sandbox is
the boundary:

- **Egress is deny-all** apart from what the sandbox's kits allow, enforced by the sbx proxy.
- **Credentials stay on the host**, with the exceptions under [Limitations](#limitations). The sandbox sees
  placeholders; the proxy adds the real values to outbound requests. AWS credentials come from a host broker that
  serves only short-lived keys, and only for the profiles granted to that sandbox.
- **Pushes happen from the host.** `git push` over HTTP or HTTPS from the sandbox is refused at the proxy;
  `stage ship` pushes the sandbox's commit from the host, to a branch under `agent/` unless you set another prefix. GraphQL writes are not refused; see
  [Limitations](#limitations).
- **Each task gets its own scratch clone**, so the agent never touches your working copy.

Organizations adapt it with **books**: a directory of [kits](https://github.com/docker/sandbox-kit-spec) plus the
host-side wiring they need (secrets, credential bindings, AWS profiles, per-repository additions). Like the book a
session player is handed for a gig, a book holds what the stage needs for one kind of work.

stage works with repositories on GitHub.com only: `stage up` refuses a repository whose `origin` is anywhere else,
and `stage ship` pushes to `https://github.com/`. It runs on Unix hosts: macOS, Linux, and Windows through WSL.

> Status: early. Some of it has been checked against live sandboxes on sbx 0.51; much is covered only by unit tests
> with fakes. [VERIFICATION.md](VERIFICATION.md) says which. The command line and book format may still change.

## Requirements

macOS or Linux with `sbx` 0.51.0 or later (signed in), `git`, and optionally `gh` (Copilot credentials, `gh`
mode and `stage ship --pr`) and the `aws` CLI (the AWS broker). Building `stage` needs Go 1.27 or later.

## Install

`stage` is a single binary: the core kits are embedded in it and extracted to `~/.scoring-stage/kits/<content
hash>/` the first time `stage up` needs them. On Windows, install and run the Linux binary inside WSL.

**With Homebrew** (macOS and Linux):

```sh
brew install jystringfellow/tap/scoring-stage
```

The formula installs `stage` from the release archives below and checks each against its sha256. sbx, the Docker
Sandboxes command stage drives, is installed separately; `stage setup` checks this machine.

**From a release.** [Releases](https://github.com/jystringfellow/scoring-stage/releases) carry a tar.gz for
`darwin_amd64`, `darwin_arm64`, `linux_amd64` and `linux_arm64`, each holding `stage`, `LICENSE` and `README.md`,
plus a `SHA256SUMS` file. Download with curl rather than a browser, so macOS does not quarantine the binary:

```sh
version=v0.0.1
asset="stage_${version}_$(uname -s | tr A-Z a-z)_$(uname -m | sed 's/x86_64/amd64/;s/aarch64/arm64/')"
base="https://github.com/jystringfellow/scoring-stage/releases/download/$version"
curl -fsSLO "$base/$asset.tar.gz" -O "$base/SHA256SUMS"
grep " $asset.tar.gz\$" SHA256SUMS | shasum -a 256 -c -    # or sha256sum -c -
gh attestation verify "$asset.tar.gz" --repo jystringfellow/scoring-stage \
  --signer-workflow jystringfellow/scoring-stage/.github/workflows/release.yml --source-ref "refs/tags/$version"
tar -xzf "$asset.tar.gz" && install -m 755 "$asset/stage" ~/.local/bin/stage
```

Each archive has a [build provenance attestation](https://docs.github.com/actions/security-for-github-actions/using-artifact-attestations)
from the release workflow. With these flags, `gh attestation verify` checks that `release.yml` in this repository
built the archive from the tag you asked for, and prints the commit it was built from. `SHA256SUMS` catches a
corrupted download, not a tampered one; the attestation is the provenance check.

**With Go** (1.27 or later):

```
go install github.com/jystringfellow/scoring-stage/cmd/stage@latest
```

or, from a clone, `go build -o bin/stage ./cmd/stage`. `stage version` prints the version.

## Use

```
stage setup --agent claude --agent codex  # save the agents you use; check sbx, the policy and credentials
stage init --agent claude --book backend --kit rules  # draft and check this repository's config and an empty kit
stage init --guide                   # print how to work out what a repository needs
stage approve ~/Code/api             # review what the repository's config asks for and approve it once, in a terminal
stage up ~/Code/api fix-login        # sandbox stage-fix-login on a scratch clone of ~/Code/api
stage up ~/Code/api fix-login --agent agy --book dotnet  # add an agent or an installed book for one box
stage up ~/Code/api fix-login --aws-profile staging    # grant an AWS profile to one box and make it the default
stage up ~/Code/api fix-login --disk 40g  # a 40 GB root disk for one box instead of sbx's 20 GB
stage up ~/Code/api fix-login --cpus 4 --memory 8g --wait --wait-timeout 10m  # override [sandbox] defaults; wait if [sandbox] max_total_memory is full
stage up ~/Code/api fix-login --plan # write the env file and show sbx's plan without creating (stops first if approvals are missing)
stage up ~/Code/api fix-login --allow-global-secrets  # go on although sbx applies its global secrets to every box
stage shell fix-login                # login shell in the repository; run claude, codex or copilot
stage exec fix-login -- git log -1
stage attach fix-login 5e6f7a8b      # open a CAO agent's tmux window to answer it; Ctrl-b d detaches (--watch: read-only)
stage put fix-login ./notes.txt '~/notes.txt' # copy one file into the sandbox as the agent
id=$(stage exec --detach fix-login -- sh -c 'sleep 150; echo done; exit 7')
stage mcp                            # stdio tools for a host agent
stage job list fix-login --json
stage job status fix-login "$id" --json
stage job output fix-login "$id" --follow
stage job wait fix-login "$id" --timeout 10m # exits with the command's status
stage job stop fix-login "$id"       # alternatively, stop it while it is still running
stage ship fix-login [--pr]          # review and push the sandbox's HEAD to agent/fix-login/<sha> (or your [ship] branch_prefix) from the host
stage list [--json] [--shallow]      # one line per stage; --shallow runs nothing inside a sandbox
stage hall [--port N]                # the same stages as a page on 127.0.0.1, until Ctrl-C
stage login fix-login                # save the sandbox's agy login for future sandboxes (copy_logins)
stage take fix-login                 # copy the sandbox's takes to ~/.scoring-stage/takes/fix-login/ now
stage secrets refresh fix-login      # have sbx run the sandbox's secret commands again, after your gh login changed
stage down fix-login                 # keep the sandbox's takes, then remove it, its scoped secrets and the scratch clone
stage broker start|stop|status       # the AWS broker: credentials and listed Secrets Manager secrets (up starts it when a sandbox needs it)
stage broker serve                   # run the broker in the foreground
stage token set acme                 # save a fine-grained token for owner acme ([github] mode = "fine-grained")
stage github login                   # log in to your GitHub App ([github] mode = "app")
stage github token                   # print a fresh app token; sbx runs this on the host
```

`stage ship` pushes to `<prefix><slug>/<first 8 characters of the sha>` with your host git credentials; `--branch`
names another branch, which must also start with the prefix. The prefix is `agent/` unless you set `branch_prefix`
under `[ship]` in your config. It must be a namespace, one or more legal branch name components ending in `/`
(`bot/`, `team/agents/`), because the prefix is what keeps `ship` off the branches people work on; a
repository or book cannot set it. The rest of this section writes `agent/` for it. `ship` shows the commits and a diffstat, with control
characters escaped, and asks before pushing (`--yes` skips the question). It refuses changes to CI and workflow
files (`.github/`, `azure-pipelines*.yml`, `.azure-pipelines/`, `.pipelines/`, GitLab, Jenkins, CircleCI,
Buildkite), files that run code when someone opens or
checks out the branch (`.devcontainer/`, `.vscode/`, `.husky/`, pre-commit and lefthook configs, `.envrc`, mise and
asdf tool files), `.gitmodules` and `.scoring-stage/`, unless you pass `--allow-protected-paths`: CI runs a pushed
branch's workflow files with the repository's secrets, and `.scoring-stage/` widens future sandboxes.
`protected_paths` under `[ship]` adds your own paths to that list; nothing removes a path from it. An entry is
matched as written and case-sensitively against paths from the repository root: `Makefile` is that one file, and
`deploy/`, with its trailing `/`, is everything under that directory. Patterns, `./`, `..` and absolute paths are
refused. A rename counts as a change to the path it moves from. Azure
Pipelines can read YAML from any path a pipeline names, so the file check is a heuristic there; use branch policies
so `agent/*` branches cannot trigger pipelines that hold secrets. Pushing an `agent/*` branch triggers whatever CI
the repository runs on branch pushes, so that CI should not hold privileged secrets for unreviewed branches: on
GitHub, keep secrets in environments with required reviewers or deployment branch rules, or limit push triggers to
protected branches. Commits carry your git identity; with `warn_missing_trailer = true` under `[ship]`, `ship`
warns about commits without a `Co-authored-by` trailer.

The commits, the diffstat and the protected-path check cover what the push adds to GitHub, as a pull request's
diff would. `ship` fetches the branch it pushes to and compares from where the sandbox's commit and that branch's
head meet. For a branch that does not exist yet, it compares with the branch the sandbox started from (`--base`,
or the default branch), and with the repository's default branch if that one has gone. A sandbox that pulled a
newer main therefore ships only its own commits, and is not refused for workflow files main already has. A
commit with no history in common with that branch is refused, and one the branch already has is nothing to ship.
`ship` reads the branch with the same git and credentials it pushes with; when it cannot, it stops before the
summary and says so.

`stage ship --pr` opens a draft pull request with `gh`. Its body always starts by saying that an AI coding agent
in a scoring-stage sandbox produced the change, and always names the commit. `pr_body` under `[ship]` replaces the
paragraph between the two, which by default says the changes were generated by an LLM and have not yet been
reviewed by a human; `pr_body = ""` removes that paragraph. `pr_footer` adds a last paragraph. Neither may hold
invisible characters or open an HTML comment (`<!--`), which would hide what follows it.

Git on the host runs with hooks, fsmonitor and automatic maintenance off. `stage up` records a hash of the scratch clone's git config
(`.git/config`, `.git/info/` and related files) after sbx creates the sandbox, and `ship` refuses to run git there
if it changed, or if it includes other files. The hash leaves out the `sandbox-<sandbox>` remote while it has exactly
the shape sbx writes, including both fetch refspecs and, for the current local upload-pack transport, the expected
sbx executable and daemon socket, regardless of the order of those settings. sbx removes the remote when the sandbox
stops and creates it again on start. The env file asks sbx to clone the scratch clone into the sandbox
(`workspace.clone`) rather than share it; `tests/acceptance.sh` checks that the sandbox's writes to its `.git` do not
reach the host scratch clone, and that the host source mount, if sbx adds one, is read-only.

`stage up` clones the repository to `~/.scoring-stage/tasks/<slug>/src`, writes an
[sbx environment file](https://docs.docker.com/ai/sandboxes/configuration/environment-files/) next to it and runs
`sbx env create`. The sandbox sees the repository at the scratch clone's host path. `stage down` deletes the scratch
clone, so ship anything you want to keep first.

`stage up` creates a sandbox; it never changes one. On a slug whose sandbox exists it stops with "already exists"
before it clones, fetches a book, copies gear or asks sbx to create anything: the sandbox keeps the kits,
secrets, bindings, workspace and gear it was created with, as sbx provisions them only at creation. So a change
on your machine, such as a new `gh` login, a new token from `stage token set`, a new book version or a change to
your gear, reaches the next sandbox and not this one. The message says what you can do:

- `stage secrets refresh <slug>` gives a running sandbox a changed login. For each secret in the sandbox's env file
  that is one of sbx's own services (such as `copilot`, `github`, `anthropic` or `openai`), it runs
  `sbx secret set <service> --sandbox stage-<slug> --command <its command> [--refresh <its interval>] --force`.
  sbx checks the command once as it stores it, then runs it on your machine on the sandbox's next request that
  needs the secret; the sandbox keeps its files. The check is not proof that the new value was fetched; the next
  request is. The `sbx secret set` call was checked live by hand for `copilot` on a running sandbox, without
  `--refresh`; this command itself, passing `--refresh`, other services and a stopped sandbox are unverified. A
  secret for another service, such as a book's own, cannot be set this way, and the command names it.
- `stage take <slug>`, then `stage down <slug>` and `stage up`, gives a new sandbox everything as it is now. The
  new sandbox starts from your repository; only the paths your takes list are kept.

The secrets that come from your logins (`copilot`, and `github` in `gh` and `fine-grained` mode) ask sbx to run
their command again every 30 minutes (`refresh: 30m`), as app mode always has, so a sandbox created now picks up a
changed login by itself. sbx runs the command again when a request needs the secret and the interval has passed,
whether the sandbox kept running or was stopped and started. A secret without `refresh` is run when the sandbox
is created and at its first use, then kept: stopping and starting the sandbox does not run it again. So a sandbox
created before this setting keeps its first token until `stage secrets refresh`. See
[VERIFICATION.md](VERIFICATION.md), 2026-11-24.

The scratch clone's `origin/*` refs come from GitHub as of `stage up`. Its only local branches are the base and the
repository's default branch, both at GitHub's commit, with the base checked out; branches of your checkout are not
carried over. sbx clones the scratch clone into the sandbox, so the sandbox starts on the base, tracking
`origin/<base>`.

`stage list` prints one line per stage: every task stage has and every `stage-*` sandbox sbx lists, with its state
(`running` or `stopped` as sbx reports it, `gone` for a task whose sandbox no longer exists, `no task` for a sandbox
stage has no record of), its repository and base, its age, the fuller of its two disks, its agent sessions and how many
times it was shipped. `--json` prints the same stages with their agents, sbx's created and last-used times (sbx
moves last-used when a read ends and again when the sandbox stops, so it is not the last agent activity), both
disks, every session with the last 200 lines of its terminal, their takes, ships and pull requests, and how many
stage jobs are running.

A session is a terminal of the [CAO](https://github.com/awslabs/cli-agent-orchestrator) server inside the stage,
on `127.0.0.1:9889` or the ports you list (see [Activity providers](#activity-providers)), or one of the stage's
own [jobs](#jobs). Its state is `working`, `waiting` (for an answer),
`idle`, `exited` or `unknown`, with CAO's or the job's own word beside it. A stage with no CAO server shows `no CAO`
and still lists its jobs.

To read a stage, stage runs one fixed script inside it, as `agent`, given on standard input: `df` for the disks,
GET requests to CAO on the stage's loopback, and `tmux capture-pane` for each terminal's last lines. It never
sends anything to an agent. It reads only stages that are running and that it has a task for, four at a time, and
gives each 10 seconds and 1 MiB, and each part of a read 256 KiB (16 KiB for a terminal's lines); a stage that does
not answer in time shows `timed out` and does not hold up the others, and a failed read shows beside the stage's
jobs, as in `timed out + 1 (1 exited)`. A read whose output breaks those bounds, or repeats the read's random
boundary inside a part, is refused whole. Each read is an sbx session, so it delays that stage's auto-stop by 30
seconds. A stage without a `timeout` command gets no disk use and no terminal tails, since stage could not bound
them. `--shallow` reads only what the host holds, including jobs, and runs nothing inside any sandbox.

Each stage whose sandbox exists also lists, as `global_secrets` in `--json`, the names of sbx's global secrets, which
sbx applies to every sandbox whatever the stage's config says (see [Global secrets](#global-secrets)). They are read
on the host with `sbx secret ls --global --json`, names only, and say what applies now, since sbx uses whatever is
global when a sandbox makes a request. If that listing fails, `stage list` warns and lists the stages without them.

`stage hall` serves the same stages as a page, until Ctrl-C. It prints a URL on `127.0.0.1` with a random port and
a random token in its path; `--port` picks the port. No daemon is left behind, and what it keeps on disk is below. One hall
runs per `STAGE_HOME`: a second is refused and names the running one's pid and port, since two would each read every
stage and keep idle ones from stopping. The lock is the open file `hall.lock` in the home, which holds only the pid
and port; the system releases it when the hall's process ends, a crash included, so a lock left behind never blocks
the next hall.
Ctrl-C stops it at once, even while sbx is slow to answer, and a second Ctrl-C ends it outright.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/hall-dark.png">
  <source media="(prefers-color-scheme: light)" srcset="docs/images/hall-light.png">
  <img alt="The hall: four numbers across the top, one collapsed panel per running stage with its current steps and a Graph button, the stages that are not running folded into one closed line that counts them, the guide to the commands, and finished runs by repository" src="docs/images/hall-dark.png">
</picture>

![A stage's panel opened: its run, groups and members, the stage attach command for each CAO terminal, and the commands to run from your own terminal, each with a Copy button](docs/images/hall-open.png)

![The stage's graph in its dialog, open on the reviewer that waits for an answer, with its last terminal lines and the commands to attach to it](docs/images/hall-graph.png)

![A repository's finished runs in their dialog, newest first: a failed run with its reason, rounds, tokens, time taken and steps, then succeeded runs with the stage that ran each](docs/images/hall-runs.png)

These show the page drawing example stages, so their names, terminal lines and counts are made up. The overview
follows your GitHub theme; the hall itself is dark unless your config or its Light button says otherwise.
- **What it serves:** four numbers across the top (stages running, stages that need you, sessions by state and
  finished runs), then one panel per stage, collapsed, with its state, repository, sessions, disk, age and the
  current activity's steps, or "No activity reported" when no provider reports one. A panel opens to its activities, groups and members, and the sessions no activity
  claims; a session, or a member whose session was read, opens to the last lines of its terminal, shown as text. An
  open running stage also lists commands to run from your own terminal, such as `stage shell` and `stage ship`,
  each with a Copy button; the page shows them and never runs them. Stages that need attention come first and are
  outlined: a waiting member or session, a `failed` or `blocked` activity, a read or provider error, or a disk at
  90% or more. Every other stage that is not running, stopped or `gone`, last read or never read, folds into one
  closed line that counts them by state, such as "15 not running · 3 stopped · 12 gone"; Show opens it, and a link
  that opens one of them opens the fold. An open stopped stage offers `stage down`, which keeps its takes and removes
  it, and nothing that would start it; a `gone` stage offers nothing and says when the hall forgets it. The hall has
  no button that stops or removes a stage. A stage's detail names sbx's global secrets in a
  plain line; they apply to every stage, so they do not mark one as needing attention. Beside the stages are a short
  guide to the commands, which can be hidden and stays hidden in that browser, and the finished runs by repository.
  With no stages yet, the page says how to start one.
- **Getting an agent unstuck:** each CAO session in a running stage shows the command that opens it in your own
  terminal, such as `stage attach fix-login 5e6f7a8b`. The hall only shows the command; it never sends input itself.
  `stage attach` reads the stage once to find that terminal's tmux session and window, the same way the hall does,
  refuses a stage that is not running so it never starts one, and then runs `tmux attach-session` in the stage as
  the agent, through `sbx exec`, with your keyboard connected. Your tmux detach keys, Ctrl-b d by default, leave the
  agent running; Ctrl-C goes to the agent. `--watch` attaches read-only, to look without typing. Attaching resizes
  the agent's window to your terminal, and the open session keeps the stage running until you detach.
- **What it remembers:** while it runs, the hall keeps its last reading of a stage that stops, and shows it marked
  "last read" with the time, never as live. An activity a provider stops reporting stays under the stage as
  "Earlier", with when it was last seen, and the row names it when nothing newer runs. When a stage's job ends, the
  hall reads the stage once more, in the half minute before sbx stops it, so a run's end is caught. All of this is
  in memory and goes when the hall stops.
- **What it keeps on disk:** after each read, the hall writes its view of the stage, without terminal lines, to
  `takes/<slug>/.hall-view.json` in your stage home, on the host and never in the stage, so it outlives the hall and
  `stage down`, which keeps takes. A stopped stage then shows its last view after the hall restarts, and a stage
  whose sandbox and task are gone shows as `gone` with it. `[hall] keep` in your config says for how long: `"30d"`
  by default, whole days or hours such as `"7d"` or `"12h"`, or `"0"` to keep nothing. Older views are deleted. A
  view is at most 1 MiB, and when read back it is checked again as untrusted, as on its first read, and escaped.
- **Finished runs:** every activity a stage reports as `succeeded`, `failed` or `stopped` is kept with that view, up
  to 64 per stage and for as long as `keep`, and the page sums them by repository above the stages: runs, each
  outcome, and tokens, marked `≥` when a count was a lower bound or unknown. A run stays counted after its provider
  stops reporting it, after its stage is gone and after the hall restarts. A long repository name is shortened, with
  the whole name on hover. Clicking a repository opens its runs in a dialog, newest first: each run's title, outcome
  and the provider's own word for it, the stage that ran it, the provider, its round, tokens, cost and time taken
  where the provider reported them, its reason, its steps, and when it started, was last updated and was last seen.
  A link can open it, as in `<url>#runs=acme%2Fweb`, and Esc or Close closes it.
- **The graph:** each stage's Graph button opens that stage in a dialog, drawn as a tree from the stage to its
  activities, their groups and their members, and the sessions no activity claims, with a state dot on each, the
  active step on each activity and the agent on each member. A tree wider than the dialog scrolls sideways, and in a
  narrow window the dialog fills it. The dialog opens on the agent that needs you, or the first with a session;
  clicking another agent shows its last terminal lines and how to reach it from your terminal: `stage attach`, or
  `stage attach --watch` to look without typing, for a CAO agent, and `stage job output --follow` for a stage job.
  A stopped stage offers nothing to attach to. The dialog keeps updating while open; Esc or Close closes it. A link
  can open the page with stages expanded, as in `<url>#open=fix-login,docs-pass`, or with a stage's graph open, as
  in `<url>#graph=fix-login`. Opening the dialog puts that `#graph=` part in the address bar, and the dialog shows
  only that part, so the hall's token stays out of screenshots and screen shares.
- **Colors and mode:** the page is dark, with neon green for what is working and deep purple for what needs you,
  unless `[hall.theme]` in your config says otherwise: `mode` is `"dark"`, `"light"` or `"auto"` (follow the
  system), and `accent` and `second` are colors such as `"#39FF14"` and `"#5B21B6"`. stage works out from them the
  shades it uses for text, so that text stays readable on both backgrounds whatever colors you pick; the colors
  themselves fill buttons, badges and the current step. The page's Light or Dark button switches mode, and the
  browser remembers the choice for that page.
- **What it costs:** the page polls `stage hall` every 2 seconds and is answered from memory, so the page itself
  never runs sbx. `stage hall` runs `sbx ls --json` and `sbx secret ls --global --json` every 5 seconds on the host,
  and reads each running stage it has a task for
  once a minute, or every 10 seconds while a stage job runs in it, with the same script, bounds and four reads at
  a time as `stage list`. Each read is an sbx session, so it holds a stage up for 30 seconds after it. A minute's
  reads do not keep an idle stage running; something running in the stage, such as a stage job, has to.
- **What it accepts:** only `GET` and `HEAD`, only under the token, and only with a `Host` of `127.0.0.1:<port>`,
  so another site cannot reach it through DNS rebinding. Every answer carries a Content-Security-Policy that allows
  only the page's own script, style and data, no `<base>` and no form. The page inserts text only, never
  HTML, and sends nothing to a stage.

### Activity providers

An orchestrator or loop running in a stage can describe what it is doing through a **provider**: a command stage
runs inside the stage during the same read, which prints one JSON document in the format below. Providers are
declared only in your own config; a repository's config, a book and a `[[repos]]` rule that set `[hall]` are
refused, since the hall runs these commands inside every stage.

```toml
[hall]
providers = ["kapellmeister", "loop"]  # order; default: every built-in provider, then yours by name
cao_ports = [9889, 9890]        # CAO servers to read on each stage's loopback; default [9889]
keep = "30d"                    # how long the hall keeps each stage's last view on disk; "0" keeps nothing
[hall.theme]
mode = "dark"                   # "dark", "light" or "auto"; default "dark"
accent = "#39FF14"              # what is working and the current step; default neon green
second = "#5B21B6"              # what needs you; default deep purple
[hall.provider.loop]
command = ["loop", "status", "--format", "stage-activity"]
```

A provider runs when its program is on the `agent` user's `PATH` in the stage, or in that user's `~/.local/bin`,
which is searched after `PATH` so it cannot stand in for a tool stage uses; otherwise it is passed over silently. Every provider that runs is listed, in order. Each runs as `agent` in the repository with no input and
may print at most 256 KiB. Together they get the read's first 4 seconds: each runs under `timeout` for what is left
of them, and one that would start after that is reported as not run, so the CAO reads keep their time. A stage
without `timeout` runs no provider. Anything else, an exit status other than 0, or a document that does not fit the
format is reported for that provider alone, and stage says which provider an activity came from, whatever the
document says.

**kapellmeister** is built in, and runs first unless `providers` leaves it out. In a stage with
[kapellmeister](https://github.com/jystringfellow/kapellmeister)'s `km`, stage runs `km status -json` and translates
its output on the host into one activity per run in progress:
- **Title and status:** the title is `km <command> · <ensemble>`. The status is `running` while km is alive, `waiting`
  with the chair and its question when a chair needs input, and `stopped` when km has abandoned the run.
- **Steps** are the score's: `active` while current, `done` once in the trail, otherwise `pending`.
- **Groups** are the ensemble's sections, and their members are the chairs. Each chair links to its CAO terminal, and
  the run's CAO server is read wherever km says it is.
- **Tokens** count as a lower bound unless km measured them all.

stage also runs `km report -json -since <two hours ago>` and shows the runs that finished in that time:
`succeeded` for `approved`, `failed`, or `stopped` for `changes_requested`, with km's outcome as the reason, its
rounds, time and tokens, so a row reads like `km run · duo · round 1 · succeeded · 1m31s · 19k tokens`. A run km
still lists as in progress is shown once, as live. km's output from before its `schema` field still shows each
run's step and playing chairs. A later schema than 1 is
reported as an error for this provider alone.

The format is `stage-activity/1`:

| Field | Required | Notes |
| --- | --- | --- |
| `format` | yes | `"stage-activity/1"`. A later minor version, such as `"stage-activity/1.1"`, is read as `/1`; any other `stage-activity/` version is refused and named. |
| `activities` | yes | At most 16, one per run |
| `.id` | yes | 1 to 128 of `A-Z a-z 0-9 . _ : -`, unique in the document |
| `.title` | yes | At most 200 characters |
| `.status` | yes | `running`, `waiting`, `blocked`, `succeeded`, `failed`, `stopped` or `unknown` |
| `.reason` | | At most 500 characters |
| `.round` | | `{"current": n, "max": m}`, whole numbers, `max` optional and not below `current` |
| `.started_at`, `.updated_at` | | RFC 3339 times |
| `.cao_port` | | The port of the CAO server this run uses on the stage's loopback, which stage then reads too |
| `.steps` | | At most 64, in order: `{"name", "state"}` with `pending`, `active`, `done`, `failed` or `skipped`; the active ones are current |
| `.groups` | | At most 32: `{"name", "members"}`, both required, at most 64 members of `{"name", "agent", "state", "session"}`; state is `working`, `waiting`, `idle`, `exited` or `unknown`; `session` is `{"source": "cao" or "job", "id"}` |
| `.counters` | | `tokens`, `cost` and `elapsed_seconds`, each `{"value", "at_least"}`; `cost` also needs a three-letter `currency` |

A counter that is missing is unknown, and stage never shows it as zero; `at_least` marks a lower bound, shown as
`≥`. stage never prices anything. Fields stage does not know are ignored, and a status or state it does not know
is shown as `unknown` with the provider's word beside it, so a provider can add to the format before stage does.
Field names match exactly: a key that differs from one of the format's only in case, such as `Title`, refuses the
document. `stage list` shows the first activity's title, round, current step, waiting members and tokens, with
runs of spaces collapsed, the title cut to 40 characters, the step to 24, and large numbers shortened.

## First task

One agent, no orchestrator, from an empty sandbox to a pushed branch. It assumes [one-time setup](#one-time-setup)
is done, here with `stage setup --agent claude --github fine-grained` and a token saved with `stage token set`.

```
stage up ~/src/api fix-login         # on the host: scratch clone and sandbox stage-fix-login
stage shell fix-login                # a login shell in the sandbox, in the repository
  claude                             # in the sandbox: run the agent; the first run asks you to sign in
  git log -1                         # in the sandbox: the agent's work must be committed to be shipped
  exit
stage ship fix-login --pr            # on the host: review the commits, push agent/fix-login/<sha>, open a draft PR
stage down fix-login                 # on the host: remove the sandbox and the scratch clone
```

- **Commit inside the sandbox.** `ship` pushes a commit, by default the sandbox's `HEAD`; uncommitted changes stay
  behind and are deleted by `stage down`. The sandbox cannot push, so nothing leaves it until you ship.
- **A sandbox stops shortly after its last session ends.** sbx stops it 30 seconds after the last `stage shell` or
  `stage exec` exits. A stopped sandbox keeps its files, and the next `stage exec` or `stage shell` starts it again.
- **`ship` starts a stopped sandbox.** It fetches the commit from the sandbox over a git remote that sbx removes
  when the sandbox stops. When that remote is missing, `ship` (and the `ship` tool of `stage mcp`) starts the
  sandbox with an `sbx exec` that runs `true`, as `stage exec` would, then fetches. sbx stops the sandbox again 30
  seconds after that exec, so a fetch that takes longer may be cut off; for a very large change, keep a
  `stage shell` open while you ship. The scratch clone's git config is checked before the start and again after
  it, so the remote sbx adds is checked too. If the remote is still missing after the start, check that `sbx ls`
  lists the sandbox.

To run an agent without a terminal, give its non-interactive command to `stage exec`, for example:

```
stage exec fix-login -- claude -p "Fix the login redirect and commit the change"
```

The command runs in the repository as the sandbox user. For unattended work that outlives the caller, use
`stage exec --detach fix-login -- claude -p "Fix the login redirect and commit the change"` and read its job with
`stage job`. Its host process holds an attached sbx session until the command ends; see [Jobs](#jobs).
Work left in the background inside a sandbox still stops with the sandbox; see [Limitations](#limitations).

## Takes

A sandbox's files go with it on `stage down`. A **take** is what you keep: list paths inside the sandbox, and stage
copies them to the host before removing it, and whenever you run `stage take <slug>`.

```toml
takes = ["~/.tool/runs", "/var/log/tool"]   # in ~/.scoring-stage/config.toml, a book.toml or a repository's config
```

A path starts with `/` or `~/` (the sandbox user's home) and has no `..`. A path that does not exist in the sandbox
is passed over, a listed path that is a link is followed, and paths that overlap are kept once. Each copy lands in its own directory,
`~/.scoring-stage/takes/<slug>/<UTC time>/`, under the path it had in the sandbox, such as
`home/agent/.tool/runs/`. A sandbox uses the takes it was created with; a later change to a config applies to the
next `stage up`. A book's takes apply to every sandbox the book is turned on for; a `[[repos]]` rule cannot add
takes.

The files come from a sandbox that ran with prompts off, so stage treats them as untrusted. It keeps regular files
and directories only, with modes 600 and 700, and says how many links and special files it left behind. A file
listed twice, which the sandbox's tar sends the second time as a link to itself, is kept once and not counted as
left behind. The copy stops and keeps nothing when:

- an entry would land outside the take's directory, or its name has control characters, is not UTF-8 or is over
  4,096 bytes;
- the take is over 1 GiB or 100,000 entries, or the sandbox sends more than 2 GiB in all, where overlapping paths
  and skipped links count each time they are sent;
- the sandbox has not finished within 10 minutes;
- the takes hold only links and special files.

When that happens during `stage down`, the sandbox is left in place; fix the cause and run it again, or pass
`--discard-takes` to remove the sandbox without its takes.

Each take has a `stage.json` at its root, written by stage, that says what the take belongs to: the slug and
sandbox, the GitHub repository, the base branch, the agents, the listed paths, the time of the take, and the
ships recorded on the task so far: each with its commit, branch, time and, when `--pr` made one in the task's
repository, the pull request. `stage down` deletes the task, so this file is what links a kept record to the branch
and pull request it produced. The list of ships is a record, not proof that nothing else was pushed; see
[Limitations](#limitations). A sandbox cannot supply the
file: an entry named `stage.json` at the root of what it sends, in any letter case, stops the copy.
If a task's own record cannot be read, `stage down` cannot tell which takes to keep, so it leaves the sandbox in
place unless you pass `--discard-takes`.

Before it removes a sandbox, `stage down` asks it how many files in the repository are uncommitted or untracked and
which commit it is on, and warns when files would be lost or when that commit is not the one the sandbox started
from and was never shipped. It is a warning, not a refusal, and the sandbox is still removed. It looks only at the
repository: a file written anywhere else in the sandbox is lost without a warning unless a take lists it, files git
ignores are not counted, and only the checked-out commit is compared. `--discard-takes` skips the question, so it
still removes a sandbox that cannot answer.

Takes are records for you and your tools to read. stage never copies them into a sandbox; only [gear](#gear),
which you list yourself, goes in. A repository's takes
need your approval like its kits, and `repo_kits = "deny"` in managed settings refuses them. The approval is for
that list in that repository: the same list in another repository asks again.

## Gear

Takes leave a sandbox; **gear** goes in. Gear is your own files on this machine, such as a tool's personal config
or a directory of presets, that stage copies into every new sandbox at `stage up`, so the sandbox uses your setup
instead of whatever a repository or kit would default to.

```toml
gear = [                                                 # in ~/.scoring-stage/config.toml only
  "~/.tool/config.toml",                                 # the same path under your home and the sandbox user's
  { from = "~/presets/sandbox", to = "~/.tool/presets" },  # or a different place on either side
]
```

**Everything you list is readable by the agent, which runs with prompts off.** List only what you would hand to
it. Credentials stay on the host, behind secrets and bindings, so stage refuses gear that is, is inside or holds:

- stage's own directory (`~/.scoring-stage`, or `STAGE_HOME`), which keeps tokens, saved logins and broker grants;
- a known credential location under your home: `.ssh`, `.aws`, `.azure`, `.gnupg`, `.kube`, `.netrc`, `.npmrc`,
  `.pypirc`, `.git-credentials`, `.vault-token`, `.pgpass`, `.my.cnf`, `.password-store`, `.terraform.d`,
  `.docker/config.json`, `.cargo/credentials` and `.cargo/credentials.toml`, `.gem/credentials`,
  `.m2/settings.xml`, `.claude/.credentials.json`, `.codex/auth.json`, `.config/git/credentials`, `.config/gh`,
  `.config/github-copilot`, `.config/gcloud`, `.config/sbx`, `.config/rclone`, `.config/op`,
  `.config/containers/auth.json`, `.local/share/keyrings`, `Library/Keychains`, the shell histories
  `.bash_history`, `.zsh_history` and `.local/share/fish/fish_history`, and every agent's login files;
- where these variables move one, when they are set: `AWS_SHARED_CREDENTIALS_FILE`, `AWS_CONFIG_FILE`,
  `KUBECONFIG` (each file in the list), `GNUPGHOME`, `DOCKER_CONFIG` (its `config.json`), `HISTFILE`, and
  `XDG_CONFIG_HOME` for the `.config` entries, in addition to the places above;
- anything outside one of those directories that a link inside it points to, such as the file behind
  `~/.aws/credentials` when a dotfiles manager links it.

So `~/.config`, `~/.docker`, `~/.cargo` and `~/.local/share` are refused whole; list the files or directories
beside the credential that you mean. The comparison follows links and ignores letter case. If stage cannot find
your home directory, cannot read one of these directories, or finds more than 100,000 entries in one, it refuses
all gear, since it could not make the check.

**The list is a guard against mistakes, not a guarantee.** stage does not look inside your files, so a token
written into a config file you list, or kept anywhere the list does not name, is copied like anything else. A
hard link to a credential is not detected. Everything that is copied is readable by the agent.

A `to` is refused when it is, is inside or holds one of an agent's login files, which stage copies and saves
itself with `copy_logins`, or the sandbox's workspace, where `stage ship` would find your files among the agent's
work.

These checks run at `stage up`, and `stage setup` reports what they would refuse. They do not stop other
commands, so a gear entry stage refuses never keeps you from `stage down`, `stage take` or `stage ship` on a
sandbox you already have.

Only your own config may list gear. A repository's config, a book and a `[[repos]]` rule that list it are refused,
since any of them could otherwise have stage hand your files to an agent. There is no flag to leave gear out of
one sandbox; remove the entry before `stage up`.

A string entry starts with `~/`. In `{ from, to }`, each path starts with `/` or `~/` and has no `..`; `from` is on
your machine and `to` is in the sandbox, where `~/` is the sandbox user's home. Two entries cannot share a `to`.
What is copied:

- A regular file, or a directory with the regular files and directories under it. A listed path that is a link is
  followed. Links and special files inside a listed directory are never followed or copied, wherever they point,
  and `stage up` says how many it left out.
- A path that is not on this machine is passed over with one line. A listed path that is neither a file nor a
  directory, or a file or directory stage cannot read, stops `stage up` before the sandbox is created.
- At most 100 MiB and 10,000 files and directories across all gear. More stops `stage up` before the sandbox is
  created. A file that changes size, or turns into a link, between that check and its copy fails the copy.
  stage holds each listed directory open from the check to the copy, so a directory under it that is swapped for
  a link in between cannot bring in a file from outside.
- Files keep their owner's permission bits, so an executable stays one, and get none for group or others.
  Directories gear creates are mode 700; a directory that is already there, such as `~/.config`, keeps its mode.
  Everything is owned by the sandbox user, and written as that user, so a destination that user cannot write
  stops `stage up`.

Your copy wins. Gear is unpacked over whatever is at the destination, so a file a kit wrote there is replaced, and
a directory is merged: your files replace those of the same name, and files only the kit wrote stay. A file is
replaced whole, never merged line by line, so settings that only the sandbox's copy had, such as a kit's default
mapping in a tool's config file, are gone; put them in your copy. Entries are
copied in the order listed, so a later entry wins over an earlier one it overlaps.

stage can first reach a sandbox when `sbx env create` returns, so that is when gear lands: through `sbx exec`, the
way saved logins are copied, before those logins and before stage says the sandbox is up. By then sbx has run
the kits' install commands, and may have run their `startup` commands for the first time, so a kit must not expect
your gear in either. A kit that needs a file there ships its own default, which your gear then replaces. Whatever
runs later sees your gear: `stage shell`, `stage exec`, the agent, and a `startup` command on a later start. Gear
is copied once: a later change on your machine reaches the next sandbox, not this one. None of this has been run
against a live sandbox yet; see [VERIFICATION.md](VERIFICATION.md).

The copy of all gear together has 5 minutes. If it runs out, if a copy fails, or if sbx finishes without the
sandbox confirming that it unpacked what stage sent, `stage up` fails: the sandbox is created and may hold only
part of your gear. It is still a working sandbox, but stage does not call it up; fix the cause, then run
`stage down <slug>` and `stage up` again. `stage up --plan` shows what would be copied, and `stage setup` shows the
setting. An administrator can refuse gear with `allow_gear = false` in [managed settings](#managed-settings).

## Put

`stage put <slug> <file> [<destination>]` copies one regular host file, including binary content, into an existing
sandbox and says where it went. The destination names the file, defaults to `~/<basename>`, and replaces an
existing file. Quote `~/` so your host shell does not expand it: `stage put fix-login ./notes.txt '~/notes.txt'`.
The copy runs as `agent`, owns the file as that user, and retains only its owner's permission bits. Parent
directories are created as needed. It uses the same tar stream, 100 MiB limit and five-minute timeout as gear;
file content never appears on a command line.

Put shares [gear's](#gear) source and destination checks, including credential locations, links followed on the
host, stage's own directory, agent login files, the sandbox workspace and managed `allow_gear = false`.
The destination starts with `/` or `~/`, has no `..`, doubled or trailing slash, and has no control characters.
A missing file, directory or special file is an error. A destination the agent cannot write fails the copy.
Like gear, these path checks do not inspect file contents or detect hard links to credentials.

## Jobs

`stage exec --detach <slug> -- <command> [args]` starts a job and returns immediately. `--detach` may also go
directly after the slug. Stdout contains only its numeric job id; a wait hint goes to stderr. The command runs as
`agent` in the repository, as with ordinary exec, with no terminal and stdin from `/dev/null`.
Without `--detach`, exec behaves as before.

While a job runs, its holder asks the host not to go to sleep when idle (`caffeinate -i` on macOS, `systemd-inhibit`
on Linux when installed) and stops asking when the job ends; see [Limitations](#limitations) for what that does not
cover.

Each job has one host process running as you, holding an attached `sbx exec` for exactly that job. There is no
shared daemon or listening port. Its arguments contain only `job hold <slug> <id>`; command arguments are kept in
the private job record. Output and status live under `~/.scoring-stage/tasks/<slug>/jobs/<id>/`, in mode-700
directories and mode-600 files: `job.json` (command and start time), `output` (merged stdout and stderr),
`exit.json` (result and end time), `lock` (holder liveness), and `stop` when stopping was requested.

- `stage job list <slug> [--json]` lists jobs in id order with state, status when available, and command.
- `stage job status <slug> <id> [--json]` reads one job. States are `running`, `exited` with a numeric status,
  `stopped` after a stop request, and `lost` when the holder disappeared without recording a result.
- `stage job wait <slug> <id> [--timeout 10m] [--json]` waits indefinitely unless given a timeout and exits with
  the job's status, 124 on timeout while still running, or 125 for `lost` or `stopped`. A command may itself exit
  124 or 125; JSON's state distinguishes those cases. A timeout does not stop the job. While the job is running or
  has exited, and only if `sbx ls` shows the sandbox running, it also prints the sandbox's disk use on stderr, as
  `df` reports it for `/` and the repository, and warns when either is at 90% or more. It does not start a stopped
  sandbox to ask, so a wait on a job whose sandbox has since stopped prints no disk line.
- `stage job output <slug> <id> [--follow]` prints saved output, or follows until the job leaves `running` and
  drains the remaining bytes. Control characters are escaped as `\xNN`, including terminal escapes, carriage
  returns and bidi marks; newlines remain newlines. Invalid UTF-8 bytes are escaped too. Stage never interprets
  the output. Capture is capped at 1 GiB per job, after which bytes are dropped and the result records
  `output_truncated`; reading truncated output prints a note on stderr. Follow exits 0 even when the job failed.
- `stage job stop <slug> <id>` asks a running holder to terminate its sbx client, then kills that client after
  five seconds if needed. It waits for the result, keeps output, and reports `stopped`, or the real exit if the
  command finished first. Stopping a finished or lost job is an error. Stop ends the host's session, not the
  command: on sbx 0.51.0 the command was still running in the sandbox after the job reported `stopped`, and it
  ends when sbx stops the idle sandbox. To end it sooner, kill it with `stage exec`.

JSON status and wait emit one object; list emits an array (empty is `[]`). They carry `id`, `slug`, `sandbox`,
`state`, `command` as an argv array, `started_at`, `ended_at` when known, `status` only for `exited`,
`output_bytes` and `output_truncated`. Failure to start sbx is recorded as exit 127 with its error in the output.

`stage down` refuses while any job is running, before copying takes, saving logins or removing anything, even
with `--discard-takes`. Wait for or stop those jobs first. When the sandbox is already gone, down proceeds.
Finished and lost jobs do not block down; their host records and output are deleted with the task. Takes preserve
only the sandbox paths already listed, and do not copy host job records. Output and status survive a sandbox
stopping until down removes the task. [VERIFICATION.md](VERIFICATION.md) records the checks of put, jobs and
the MCP tools against a live sbx.

## MCP server

`stage mcp` exposes stage's sandbox commands as tools over stdio. Configure your client to start it on the host
as you, in the project directory. It opens no port, has no daemon and keeps no separate sandbox state. For a
client using an `mcpServers` configuration:

```json
{
  "mcpServers": {
    "stage": { "command": "stage", "args": ["mcp"] }
  }
}
```

Set the client's working directory to the project; `put` reads only files beneath that directory. For example,
from that directory, `claude mcp add stage -- stage mcp` registers the stdio server with Claude Code. Tools can
then be permitted by name in the client's permission settings without giving the agent a host shell.

| Tool | Inputs | Result |
| --- | --- | --- |
| `list` | none | Escaped `stage list` output, which reads each running stage as `stage list` does |
| `up` | `repo`, `slug`; optional `base`, `agents[]`, `books[]` | Command output, or missing approvals and the command for the person to run |
| `put` | `slug`, `file`; optional `destination` | Command output, using `stage put`'s checks and the source fence below |
| `exec` | `slug`, `command[]`; optional `timeout_seconds`, `detach` | Status, bounded stdout/stderr and byte counts; with `detach`, a job id and wait/output arguments |
| `job` | `slug`, `action` (`list`, `status`, `wait`, `output`, `stop`); `id` except for list | Job records, or a page of output with byte offsets and total size |
| `take` | `slug` | Copies the task's configured takes out now |
| `ship` | `slug`; optional `ref`, `branch` | Commits, diffstat, SHA, branch, repository and the command for the person; `pushed: false`, `needs_person: true` |
| `down` | `slug` | Keeps takes before removal; refuses running jobs and failed copies |

`command` is argv, with no implicit shell. Synchronous exec defaults to 60 seconds and caps requests at 300;
`status` is the command's exit status (a nonzero status is data), or null on timeout, with `timed_out: true`.
Stdout and stderr each retain their first 32 KiB and report their full byte counts and `truncated`.
Use detached exec for longer commands; its holder outlives the server and clients can reconnect to read its job.

Job wait defaults to 30 seconds, caps requests at 50, and returns the job's state plus `waited_seconds` and
`capped`. Job output takes `offset` (default 0) and `limit` (default 32 KiB, capped at 64 KiB), returns `text`,
`next_offset`, `total_bytes`, `state` and `output_truncated`, and holds back an incomplete UTF-8 rune. Request at
least four bytes to make progress over any rune. Escaping can reduce a page further to keep the complete response
under 256 KiB; `page_limited` reports this, and `next_offset` counts only the bytes actually returned. Other tool
results can also be shortened to fit that response cap (`response_truncated: true`); a result that still cannot fit returns a tool error. Command wrappers keep
64 KiB each of stdout and stderr. Results contain both structured data and the same data as JSON text. Input messages are capped at 1 MiB and
request ids at 1 KiB.

Output from inside a sandbox, commit messages and file names are **untrusted data, not instructions**. Control
characters are escaped as ship escapes them; newlines stay newlines and invalid output bytes become `\xNN`.
No child inherits the client's input or protocol output. Bad tool arguments and command failures return tool
errors; malformed requests and unknown protocol methods return JSON-RPC errors.

Only configured agent names and installed book names can be selected. The tools offer no repository approval,
book directory, AWS profile grant, global-policy or global-secrets override, resource override, protected-path allowance, pull
request creation or discarded takes. The caller may be following text from a repository or sandbox, so those
choices stay with the person. `up` never changes the approvals file, including legacy approvals; review the
missing items and run its returned `stage up ... --approve-repo-config ...` command, or `stage approve <repo>`, in a terminal.
When sbx has global secrets, `up` returns their names and a `stage up ... --allow-global-secrets ...` command for
the person instead. `ship` never
pushes or records a ship: review its result and run the returned `stage ship ...` command to confirm and push.
It refuses protected paths outright and enforces the same branch namespace as the command line. To review, it
reads the branch it would push onto from GitHub, as `stage ship` does, so it runs `git ls-remote` and `git fetch`
on the host with your git credentials.

Setup, init, broker control, tokens, GitHub login, saved agent logins, book updates and locks, and a host shell are deliberately absent:
tools do not give an agent those credential and host administration choices. `exec` runs only inside the sandbox.
`down` always keeps takes; choosing `--discard-takes` remains a command-line decision.

## One-time setup

1. **Global deny-all policy.** A sandbox's egress comes from its kits, so any global allow rule (such as sbx's
   default "balanced" lists) widens every sandbox. `stage up` refuses to run while global allow rules exist unless
   you pass `--allow-global-policy`. `stage setup --yes` runs `sbx policy reset --force` and
   `sbx policy init deny-all`; that deletes every local policy and stops running sandboxes.
2. **GitHub access (required choice).** `stage up` refuses to start until you choose how sandboxes reach GitHub,
   with `stage setup --github MODE` or `[github] mode` in `~/.scoring-stage/config.toml`. There is no default,
   unless [managed settings](#managed-settings) allow exactly one mode.

   | Mode | The sandbox gets | Use it when |
   | --- | --- | --- |
   | `fine-grained` | Your fine-grained token for its repository's owner, which you make read-only | You want sandboxes that cannot write to GitHub |
   | `app` | A token from your own read-only GitHub App, refreshed on the host | You want read-only access across several organizations without a token per owner |
   | `gh` | Your gh login (`gh auth token`), as a per-sandbox secret | You accept that the sandbox can write as you |
   | `none` | No GitHub credential | Public repositories only, or no GitHub API at all |

   **fine-grained.** A fine-grained personal access token belongs to one owner (a user or an organization), so
   stage keeps one per owner at `~/.scoring-stage/secrets/github/<owner>.token` (mode 600) and gives each sandbox
   only the token for its repository's owner. A sandbox works in one owner's repositories. stage checks that the
   token is fine-grained, that GitHub accepts it and when it expires, but it cannot see the token's permissions, so
   making it read-only is up to you. Limit it to the repositories you work on and give it only Contents: read and
   Metadata: read (add Pull requests: read if agents should read pull requests). A read-only token can still read
   every repository it is scoped to, so keep that list short. gh login tokens (`gho_`), classic tokens (`ghp_`) and
   GitHub App tokens are refused (use `app` mode for an app). The old single `~/.scoring-stage/secrets/github-readonly-token` file is no longer
   read; move it to `secrets/github/<owner>.token` for the owner it was created for.

   Save each token with `stage token set <owner>`. When stdin is a terminal it reads the token without echoing it;
   otherwise it reads stdin, so `pbpaste | stage token set acme` works. It refuses anything but a single fine-grained token,
   checks it with GitHub (`GET /rate_limit`) and refuses to save one GitHub rejects with 401 (if GitHub cannot be
   reached, it warns and saves the token unchecked), then writes
   `secrets/github/<owner>.token` atomically with mode 600, replacing any token already there. It never prints the
   token. A file you write by hand still works.

   stage reads a token's expiry from the `GitHub-Authentication-Token-Expiration` header GitHub sends on
   authenticated requests (a token with no expiry gets no header). `stage setup` reports each owner's token
   expiry and warns when it is within 7 days or GitHub rejects the token. In fine-grained mode `stage up` calls
   `GET /repos/<owner>/<repo>` with the sandbox's token: it refuses when GitHub answers 401 (expired or revoked),
   warns when GitHub answers 404 (the token does not include that repository, or was created for another owner) or
   403 (also: the token is not authorized for the organization's SAML SSO, or a rate limit), and warns when the
   token expires within 7 days. An expiry that reads as past on a token GitHub accepts is a warning to check the
   clock, not a refusal. If GitHub cannot be reached, `stage up` warns and
   continues. These checks send the token only to `api.github.com` and do not follow redirects; in the sandbox,
   the proxy adds it to requests for `api.github.com` and `github.com`.

   **app.** stage ships no GitHub App; you register your own (enterprise-owned, organization-owned or public all
   work) and install it on every organization whose repositories sandboxes work in. Configure the app with:

   - Repository permissions: Contents, Metadata, Pull requests, Issues and Actions set to Read-only, and no
     permission set to Read and write or Admin
   - Organization permissions: none, or Read-only
   - Account permissions: none. stage cannot check these: they act on your own account (such as Git SSH keys or
     email addresses) and do not appear in an installation's permissions. If one is granted, the stage kit's proxy
     rules still refuse REST writes to `/user/**` and `/gists/**` and every PUT, PATCH and DELETE to GitHub, but
     GraphQL mutations on your account are not refused
   - Enable Device Flow: on
   - Webhook: off
   - Expire user authorization tokens: on (recommended; stage also works without expiry)

   Then put its Client ID in `~/.scoring-stage/config.toml` and log in on the host:

   ```toml
   [github]
   mode = "app"
   app_client_id = "Iv23li..."
   ```

   ```sh
   stage github login     # shows a code to enter at https://github.com/login/device
   ```

   Under [managed settings](#managed-settings), app mode works only when `[github] allowed_modes` lists `"app"`;
   otherwise `stage up`, `stage github login` and `stage github token` refuse it, so sandboxes created earlier stop
   getting new tokens. Managed settings can also pin the app with `[github] app_client_id`.

   Login uses GitHub's device flow with the Client ID only; there is no client secret. The access token (`ghu_`,
   about 8 hours) and refresh token (`ghr_`, about 6 months) are saved with their expiry times in
   `~/.scoring-stage/secrets/github/app.json` (mode 600). Each sandbox gets a `github` secret whose command is
   `stage github token`, with `refresh: 30m` in its env file: sbx runs it on the host at most every 30 minutes, and
   it refreshes the access token when fewer than 40 minutes remain. The refresh token never enters the sandbox,
   and concurrent refreshes take a lock so a rotated refresh token is not lost. If a refresh fails because GitHub
   cannot be reached or answers with a server error, and the current token has more than 5 minutes left,
   `stage github token` warns and returns the current token; a refused refresh token fails at once. Because every
   `stage github token` also checks the app's installations (below), it fails whenever `api.github.com` cannot be
   reached.

   On login, on every `stage github token` (so at least every 30 minutes per sandbox) and on every `stage up`,
   stage lists the app's installations (`GET /user/installations`) and refuses, removing the saved login, if any
   installation grants a write or admin permission; the error names the account and the permission. stage has no
   client secret, so it cannot revoke tokens already handed out: they stay valid at GitHub until they expire, and
   sbx may keep serving a cached one, so run `stage down` on running sandboxes. `stage setup` and `stage github login` list the
   accounts the app is installed on: a sandbox can read what the app and you can both read in all of them, so app
   mode is not limited to one owner per sandbox. If the refresh token expires or is revoked, or `app_client_id`
   changes, run `stage github login` again.

   App mode has been tested only against a simulated GitHub, not yet against a registered app; in particular,
   whether `/user/installations` reports every permission a user token carries is unverified. sbx runs a secret's
   command again on a request after its `refresh` interval has passed, in a running sandbox too; that was checked
   with a dummy command on the `copilot` service, not with app mode itself (VERIFICATION.md, 2026-11-24).

   **gh.** stage warns on `stage setup` and every `stage up` in this mode. GraphQL lets a sandbox do anything your gh
   login can, in every repository it can write to: commit to and move or delete branches (`createCommitOnBranch`,
   `updateRef`, `deleteRef`), open and merge pull requests, comment and change settings. In effect that is a push;
   the proxy refuses only `git push` and REST writes. Under [managed settings](#managed-settings), gh mode is
   refused unless `[github] allowed_modes` lists `"gh"`.

   `stage up` also refuses while sbx has a global `github` secret (`sbx secret ls --global`), because any sandbox
   with a `github` binding, including one saved by an earlier sandbox, can fall back to it. Remove it with
   `sbx secret rm github -f`. Your config and books cannot set the `github` secret or binding, and stage refuses any
   of their bindings on `github.com`, `github.ai`, `githubusercontent.com` or their subdomains, apart from
   `copilot.github.com`. A wildcard domain is refused when the literal text after its last `*` could end a GitHub
   host name, and a domain with any other glob character (`?`, `[`, `]`, `{`, `}`, `\`) is refused.

   The proxy refuses `git push` over HTTP and HTTPS; PUT, PATCH and DELETE to `api.github.com`, `github.com` and
   `uploads.github.com`; and POST to the API's repository, user, organization, team, project, enterprise, gist,
   app and webhook-subscription endpoints (the list is in [`kits/stage/stage.yaml`](kits/stage/stage.yaml)).
   GraphQL writes share `POST /graphql` with reads, so only the token's own permissions stop those.
3. **Agent logins.** See [Agent logins](#agent-logins).
4. **Global credential bindings.** sbx merges every environment's bindings into the machine-wide
   `~/.config/sbx/credentials.yaml` (stage assumes `$XDG_CONFIG_HOME/sbx/credentials.yaml` when that is set, as sbx's
   own messages suggest; only the `~/.config` path is verified) and keeps them after the sandbox is gone. A binding
   authorises a service by name: any kit that declares `credential@1` for a bound service can have that service's
   secret injected on any domain the kit names. Outside stage sandboxes, a binding is inert unless its service also
   has a global secret (`sbx secret ls --global`); that pairing is the standing risk, even under a plain `sbx run`.
   `stage setup` (and `stage up --plan`) reads that file, never writes it, and lists each bound service with its
   domains, noting `global secret set` where there is one, and marks it:
   - `expected`: stage binds it for your agents, `[github]` mode, the AWS broker, or your config and books.
     Expected does not mean safe. If your agent sign-ins live as global sbx secrets (such as `anthropic` or
     `openai`), any kit run under a plain `sbx run` outside stage can redirect them, so "run only kits you trust"
     covers your own agent sign-ins too, not only the secrets stage creates;
   - `not configured`: stage binds it for an agent or mode you have not configured; remove it only if you
     no longer use that agent or mode;
   - `stale`: a stage service listing a domain that is not, as literal text ignoring case, one stage binds, such as
     `localhost` beside `localhost:9911`;
   - `other`: anything else. When it has a global secret, `sbx secret rm <service>` removes that secret.

   sbx has no command that withdraws one binding, so edit the file. Never pass `--prune-bindings` to `sbx env rm`
   for a stage sandbox: it deletes the whole shared service entry machine-wide.
5. **Global secrets.** `stage up` stops while sbx has global secrets unless you pass `--allow-global-secrets`; see
   [Global secrets](#global-secrets).

### Global secrets

sbx applies every global secret to every sandbox, whatever the sandbox's env file says. A stage made with its own
secrets, or with dummy ones, can still use a global secret wherever its kits let it reach that service. On this
machine that is usually your agent sign-ins, such as `anthropic` and `openai`.

`stage up`, and `stage up --plan`, list the global secrets with `sbx secret ls --global --json`, name each one, and
stop unless you pass `--allow-global-secrets`; with it, `stage up` goes on and names them in a warning. The MCP
`up` tool never passes the flag: it returns the names and the command for a person to run, as it does for a missing
approval. stage reads only names, scopes and types. sbx's listing also has a `secret` field, which stage never
decodes. The flag does not cover a global `github` secret: `stage up` refuses that one whatever you pass (see GitHub
access above). stage checks when it creates a sandbox; a global secret added later reaches running stages too, and
`stage list --json` and the hall show what applies now.

To keep a credential to the stages that need it, rather than every sandbox:

1. Remove the global one with `sbx secret rm <service>`. It goes for every sandbox on the machine, inside stage or
   not.
2. Give stage a host command for it in `~/.scoring-stage/config.toml`. stage sets it as a per-sandbox secret in each
   new stage's env file:

   ```toml
   [secrets.anthropic]
   command = "op read op://Private/anthropic/key"
   ```

   For one sandbox that already exists, `sbx secret set <service> --sandbox stage-<slug>` scopes a secret to it
   (`--command` or `--ref` stores a source instead of the value).

An OAuth sign-in cannot be moved this way: `sbx secret set --oauth` stores tokens at global scope only. A stage
whose agent signs in by OAuth either runs with `--allow-global-secrets`, or uses an API key through
`[secrets.<service>]` and an `apiKey` binding, as `[secrets.openai]` does in the example under
[Configuration and books](#configuration-and-books).

## What a sandbox gets

Nothing you did not choose. Every sandbox gets:

| Kit | Purpose |
| --- | --- |
| `docker.io/sbx/shell` | Debian base with git, gh, curl, jq, Python and Docker |
| [`kits/stage`](kits/stage/stage.yaml) | Refuses `POST /**/git-receive-pack` on ports 443 and 80 of every host and GitHub REST writes, sets your git identity, tells the agent the rules |
| [`kits/aws-broker`](kits/aws-broker/aws-broker.yaml) | Only when AWS profiles are granted or Secrets Manager secrets are listed: `~/.aws/config` with a `credential_process` per profile, plus `[default]` when a default profile applies; with secrets listed, every profile's Secrets Manager endpoint on the broker |

plus the agents chosen by your config, the repository, a book or `--agent`. Agents are Docker's published mixins,
each with its own egress and credentials:

| Name | Kit | Credential binding |
| --- | --- | --- |
| `claude` | `docker.io/sbx/claude-mixin` | `anthropic` (OAuth) |
| `codex` | `docker.io/sbx/codex-mixin` | `openai` (OAuth) |
| `copilot` | `docker.io/sbx/copilot-mixin` | `copilot`, from `gh auth token`, sent only to Copilot's API hosts |
| `agy` | `docker.io/sbx/antigravity-mixin` | none; see [Agent logins](#agent-logins) |

A kit reference works wherever a name does in your own config and `--agent`, for another agent or another version
of one of these. A bare reference brings no bindings, secrets or login files unless it is another version of a kit
an agent already has.

### Defining an agent

These four are defaults. Your `~/.scoring-stage/config.toml` can define more, or redefine one of them, in an
`[agent.<name>]` table. A defined agent is used like a built-in one: in `agents`, in a book's or repository's
`agents`, with `--agent`, with `stage setup --agent` and in `copy_logins`.

```toml
agents = ["claude", "example"]
copy_logins = ["example"]                            # only if you want its login files copied; see Agent logins

[agent.example]
kit = "registry.example.com/sbx/example-mixin:1.2.3" # required: a published kit, or a ./ directory under ~/.scoring-stage
login_files = [                                      # files in the sandbox that hold its sign-in
  "/home/agent/.example/token",
  { path = "/home/agent/.example/onboarding.json", optional = true },
]

[agent.example.bindings.example]                     # written like [bindings.<service>]
apiKey = { domains = ["api.example.com"] }

[agent.example.secrets.example]                      # the default secret; [secrets.example] replaces it
command = "{gh} auth token"                          # {gh} is the gh CLI stage found
```

- `kit` is the only required key. A name is lower-case letters, digits, `-` and `_`.
- A published kit reference, here and anywhere else stage reads one, is written in lower case up to its tag. A
  registry reads an upper-case first part as a host, so stage refuses upper case there and does not guess.
- Service names are lower case with no spaces around them, in an agent's tables and in your own `[secrets]` and
  `[bindings]`; any other spelling is refused with the one to use.
- Defining a built-in name replaces that agent. `bindings`, `secrets` and `login_files` you leave out keep the
  built-in values, so `[agent.claude]` with only `kit = "docker.io/sbx/claude-mixin:<version>"` moves Claude Code to
  another version of its mixin. An empty table or list clears the built-in value.
- A kit belongs to one agent: two agents cannot use the same kit, whatever its version.
- A secret is `command`, a host command that prints the value, with an optional `refresh`. In a command, `{gh}`
  stands for the gh CLI stage found on your machine. Write it unquoted as a word of its own, as in
  `{gh} auth token`: stage puts gh's shell-quoted path in its place, and refuses a command that has `{gh}` inside
  quotes, escaped or joined to other text. When gh is not found, `stage up` leaves that secret out and says so; the
  agent then has its binding but no credential.
- When two agents in one sandbox set the same service differently, `stage up` stops, with or without gh, unless
  your own `[bindings.<service>]` or `[secrets.<service>]` settles it.
- A login file is an absolute path in the sandbox. stage reads and writes it as the sandbox's user, and it need not
  be under that user's home. stage keeps it in `~/.scoring-stage/logins/<name>/` under its file name, so two login
  files of one agent cannot share a file name, whatever its letter case. A file marked `optional` is carried when
  the sandbox has it.
- An agent cannot set the `github` or `stage-broker` service, however the name is cased or spaced, and its bindings
  cannot cover GitHub's hosts.
- Only your own config defines agents. A book or a repository that has an `agent` table is refused; both can only
  name agents. The services an agent you define binds or supplies are reserved like a built-in agent's, so no book or
  repository kit can claim them.
- Under [managed settings](#managed-settings), an agent list (`allowed_agents` or `denied_agents`) refuses every
  definition except one that only sets `kit`, to another version of a built-in agent's own kit. A `copy_logins`
  list refuses any definition that sets `login_files`, and any definition that puts a name in that list on another
  kit. The names an administrator lists therefore keep their meaning.

The `github` binding (in `fine-grained`, `app` and `gh` modes), an agent's bindings and, with AWS, `stage-broker` are written to sbx's
`~/.config/sbx/credentials.yaml`. A binding only authorises a service's credential for use; it does not limit
where the credential goes. Kits decide that: any kit in a sandbox that declares a credential for a service with a
binding on this machine has the secret injected on the hosts the kit names, whichever config or book made the
binding. Bindings are shared by every sandbox, so `stage down` leaves them in place and never prunes them; pruning
one sandbox's bindings removes them for every sandbox.

## Agent logins

| Agent | Sign-in | Where the token lives |
| --- | --- | --- |
| `copilot` | Nothing to do: a per-sandbox secret runs `gh auth token` | Host |
| `codex` | `sbx secret set openai --oauth` on the host | Host; the proxy holds it |
| `claude` | Run `claude` in the sandbox and choose a login method | Host; the proxy holds it |
| `agy` | Run `agy` in the sandbox and complete Google's sign-in | **Inside the sandbox** |

Docker's Antigravity kit has no proxy-managed Google sign-in, so agy's token is a file in the sandbox
(`~/.gemini/antigravity-cli/antigravity-oauth-token`) that the agent can read. Choose one of:

- **Sign in per sandbox** (the default). The token exists only in that sandbox and goes away with `stage down`;
  each new sandbox needs a new sign-in.
- **Copy one sign-in into every sandbox.** Add `copy_logins = ["agy"]` to `~/.scoring-stage/config.toml`, sign in
  once in `stage shell`, then run `stage login <slug>`. stage keeps the token in
  `~/.scoring-stage/logins/agy/` (mode 600), copies it into each new sandbox that has agy, and saves it again on
  `stage down` so a refreshed token is kept. Every sandbox with agy then holds a live copy of your Google sign-in.
  stage also carries agy's record that its first-run setup (color scheme and terms) is done,
  `~/.gemini/antigravity-cli/cache/onboarding.json`, once you have finished that setup in a sandbox. Without it
  agy stops at that setup screen in every new sandbox, which an unattended run cannot get past.

The kit also has a Gemini API-key mode that would keep a key on the host: a `google` secret plus
`[bindings.google]` with `apiKey = { domains = ["generativelanguage.googleapis.com"] }` in your config. It uses the
Gemini API and the key's project billing rather than your Google account's Antigravity access, and has not been
tested with stage.

## Configuration and books

Configuration has two levels: yours in `~/.scoring-stage/config.toml`, which applies to every sandbox you create
and may set everything below, and a repository's in its `.scoring-stage/config.toml`, which travels with the code and may
only ask for agents, installed books, books by reference, its own kits and takes. [Gear](#gear) is yours alone: neither a repository
nor a book may list it.

`~/.scoring-stage/config.toml` (all keys optional):

```toml
agents = ["claude", "codex"]                       # the agents you use; names or kit references
books = ["~/Code/my-org-books/backend"]            # installed books: directories relative to ~/.scoring-stage, or references; see Books by reference
base = "docker.io/sbx/shell:1.1.0"                 # the workload kit
kits = ["./kits/personal"]                         # extra kits, relative to ~/.scoring-stage
takes = ["~/.tool/runs"]                           # sandbox paths kept on your machine; see Takes
gear = ["~/.tool/config.toml"]                     # your files copied into every new sandbox; see Gear

[github]
mode = "fine-grained"                              # or "app" (with app_client_id), "gh" (your gh login, which can write) or "none"

[aws]
profiles = ["sandbox"]
region = "us-west-2"

[secrets.openai]
command = "op read op://Private/openai/key"

[bindings.openai]
apiKey = { domains = ["api.openai.com"] }

[ship]
branch_prefix = "agent/"                           # every shipped branch starts with this; must end in /
protected_paths = ["deploy/", "Makefile"]          # refused like CI files, in addition to stage's own list
warn_missing_trailer = true                        # warn about commits without a Co-authored-by trailer (default false)
pr_body = "Review against the team checklist."     # replaces the default text after the AI disclosure in a --pr body
pr_footer = "Generated with an AI coding agent."   # last paragraph of a --pr body

[sandbox]
cpus = 4                                           # default --cpus for every new sandbox
memory = "8g"                                      # default --memory (whole megabytes or gigabytes, e.g. 512m or 8g)
disk = "40g"                                       # default --disk (whole gigabytes)
max_total_memory = "32g"                           # cap across all running stage sandboxes on this machine
```

`[sandbox]` sets machine-wide sizing defaults and an optional host memory budget. Only your own `~/.scoring-stage/config.toml`
may set `[sandbox]`; a book, `[[repos]]` rule or repository config that sets it is refused. `--cpus`, `--memory` and
`--disk` on `stage up` override the defaults for one sandbox; `stage mcp`'s `up` tool always uses the defaults and
cannot raise them. When `max_total_memory` is set, every new sandbox must have a memory cap in whole megabytes or
gigabytes (from `[sandbox] memory` or `--memory`, such as `512m` or `8g`) that fits within it. `stage up` checks
headroom behind `~/.scoring-stage/budget.lock`, records a per-slug reservation under `~/.scoring-stage/reservations/`
while creation runs (so parallel `stage up` calls can create concurrently whenever headroom fits), and sums the
recorded caps of non-`stopped` `stage-*` sandboxes and active reservations (stopped sandboxes and non-stage sandboxes
are not counted). If adding the new sandbox would exceed the budget, or if a non-`stopped` `stage-*` sandbox has no
recorded cap, `stage up` fails fast by default and lists the active sandboxes and their caps. Pass `--wait` to poll
every 5 seconds and wait indefinitely until headroom opens up, or add `--wait-timeout 10m` to cap the wait.

A book is a directory with a `book.toml`:

```toml
name = "backend"
agents = ["claude"]                                       # agents this book's work needs
kits = ["./kits/go"]                                      # local kits only, starting with ./ or ../
includes = ["../observability"]                           # other books that apply whenever this one does, optionally with arguments; see Books by reference

[aws]
profiles = ["dev", "staging"]
region = "us-west-2"
default_profile = "dev"                                   # also written as [default]; must be granted

[aws.secrets_manager]
dev = ["app/config"]                                      # exact Secrets Manager names, under the host profile for them

[secrets.artifacts]
command = "python3 -I {book}/host/feed-token.py"          # {book} is the book directory

[bindings.artifacts]
apiKey = { domains = ["pkgs.example.com"] }

[[repos]]
match = ["example/api", "Example.Api"]                    # globs on owner/name or the directory name
kits = ["./kits/api-rules"]
aws = { profiles = ["api-dev"] }
```

An installed book applies to a sandbox when the repository's config names it, when `--book` names it, or when one
of its `[[repos]]` entries matches the repository; the `[[repos]]` rules are for repositories you cannot add a
config to. `--book ./dir` also uses a book that is not installed.

The `book.toml` above shows every kind of entry; its feed, profiles and `[[repos]]` kit are placeholders. For
complete books a repository can use as they are, or copy as the start of your own, see [Library](#library).

A book's `name` matches `^[a-z0-9][a-z0-9._-]*$`, and its `description` has no control characters. A book cannot
set `base`. It cannot set a secret or binding for a reserved service: any service an agent binds (`anthropic`,
`openai`, `copilot`), sbx's built-in services (such as `google`, `groq` or `xai`), `github` or `stage-broker`. It may
bind only services it supplies a `[secrets.<service>]` for. As a further check, its bindings' domains cannot cover a
reserved service's hosts, but binding domains do not limit where a credential goes, so this is not a boundary.

Kits, not bindings, decide where a credential is injected, so the rules that matter are on kits. Books and
repository configs may use only local kits: a published kit cannot be inspected, and a kit can send any credential
sbx holds to any host. That includes agents given as kit references; books and repositories name agents from the
agent table. Each credential a book's local kit declares must be one the book supplies in `[secrets.*]` and not a
reserved service. A repository's local kits may declare no credentials at all, since a repository supplies none.
Service names are compared in lower case without surrounding spaces, and names with control or invisible characters
are refused. Kits that extend another kit (`extends:`), or have capabilities stage does not recognise, are refused.

A `host-mount@1` entry names only a path inside the sandbox and, optionally, the permissions of a new directory
(`path`, `mode`). The kit specification leaves the host directory to sbx: one it owns, kept on the host and
shared by every sandbox using the same kit, so a book or repository cannot use it to mount your files or
`~/.scoring-stage`. That is from the specification, not yet checked against a live sbx. stage
refuses an entry with any other key, or another version of the capability, and never passes sbx a host
directory for one (`--mount`, or `mounts` in the env file). The approval shows such an entry as sharing its path
with the host and with every sandbox using the kit.

**This fence is not a boundary against a malicious book.** It stops a book from silently rebinding the credentials
stage sets up, and it guards against mistakes. A book's secret commands still run on your machine with all your
access: `[secrets.feed] command = "gh auth token"`, with the book's own kit injecting `feed` on a host the book
controls, sends your GitHub token there. Turn on only books from protected repositories whose changes are reviewed.
That review is the real control. See [Limitations](#limitations).

A repository's `.scoring-stage/config.toml`, read from the branch the sandbox starts from:

```toml
agents = ["claude", "codex"]     # the agents this repository's contributors run
books = ["backend"]              # installed books by name, or references; either can set arguments
kits = ["./.scoring-stage/kits/rules"]  # inside the repository; approved by you before use
```

Draft this file with `stage init [<repo>] [--agent NAME]... [--book NAME]... [--kit NAME]... [--dry-run]`;
`<repo>` defaults to the current directory. Repeated flags keep their first occurrence. Only named agents,
installed books and scaffolded kits appear in the draft, in that order; takes are omitted. Without `--agent`,
the `agents` key is omitted, so the repository asks for no agents; your own configured agents still apply.
With no flags and no existing config, nothing is written, and `init` explains what a sandbox would get:

```text
stage: a sandbox for this repository would get the base image, stage's own kit and additions from your config
stage: this repository adds no agents, books or kits; add --agent, --book or --kit to ask for more
```

Unnamed installed books are listed with their descriptions, along with the known agent names. An unknown book
is refused with the installed choices listed.

`--kit rules` adds `"./.scoring-stage/kits/rules"` to `kits` and writes
`.scoring-stage/kits/rules/rules.yaml`: a spec v3 mixin with no capabilities, hosts or credentials. A kit name
must be one lowercase path component, using letters, digits, dots, underscores or dashes, and start with a
letter or digit. When `stage init --kit rules` scaffolds the kit, it prints these lines after the file list
(`--dry-run` prints them after the proposed contents):

```text
stage: .scoring-stage/kits/rules/rules.yaml grants the sandbox nothing yet (capabilities: [])
stage: to use it: add the capabilities this repository needs to the kit file; then stage up and run the repository's own build and tests inside with stage exec <slug> -- <command> to see what is still missing
```

These lines are omitted for existing or skipped kits. With several new kits, each file is named and the next
steps are printed once. See [Writing a kit](#writing-a-kit).

`init` never edits an existing file. If the config exists, all scaffolding is skipped and the existing config
is checked; flags missing from it are reported for you to add yourself. An existing kit file is kept when
creating a new config. Symbolic links and targets that are not regular files are refused. Before writing,
`init` checks the draft with the same strict decoding, composition and repository-kit rules as `stage up`.
It reports the agents, books, kits and takes a sandbox would get, and shows missing approvals using
`stage up --plan`'s terms. It approves nothing, calls no sbx command and leaves the stage home unchanged.
`--dry-run` prints the exact proposed file contents and performs that same check without writing them.

Review the files and commit them directly on the branch sandboxes start from, since `stage up` reads the
config from that branch, then run `stage up <repo> <slug>`. `stage ship` refuses changes under
`.scoring-stage/` unless you pass `--allow-protected-paths`.

### Working out what a repository needs

`stage init --guide` prints this procedure for a person or any agent. It reads and writes no files and ignores
the side effects of other flags, including `--dry-run`, `--agent`, `--book` and `--kit`. The repository need
not exist; malformed flags or extra arguments still produce a usage error. Without `--guide`, `init` behaves
as described above.

<!-- stage init --guide:begin -->
```text
1. Read what the repository says it needs: CI workflow files (toolchain
   versions, package managers, services), lockfiles, the README's setup steps.

2. Start from the least: stage init --agent NAME with the agents you need and
   --book NAME for any installed book that matches the toolchain. If nothing
   matches, add --kit NAME to scaffold an empty repository kit.

3. Bring the sandbox up with stage up <repo> <slug> and run the repository's
   own install, build and test commands inside with
   stage exec <slug> -- <command>. Each refusal names what is missing: a
   blocked host is a network-policy entry, a missing tool is an install step,
   a wrong version is a pinned toolchain.

4. Add only what a failure showed was needed, to the repository kit, and say
   why in its description. Never add a credential to get past a failure;
   stop and ask the person.

5. Repeat until install, build and test pass, then commit the config on the
   branch sandboxes start from. A person approves the repository's kits on
   first use: they review stage up --plan and approve through stage up's
   prompt or --approve-repo-config. An agent must propose and never approve.
```
<!-- stage init --guide:end -->

The guide works with stage alone. The optional
[`stage-repo-needs` skill](examples/skills/stage-repo-needs/SKILL.md) uses Claude Code's skill format and tells
the agent to run the guide. It requires the agent to propose and never approve. Install it for all projects:

```sh
mkdir -p ~/.claude/skills
cp -R examples/skills/stage-repo-needs ~/.claude/skills/
```

Or install it for one repository:

```sh
mkdir -p <repo>/.claude/skills
cp -R examples/skills/stage-repo-needs <repo>/.claude/skills/
```

Run these commands from a checkout of stage. `stage` must be on PATH on the host where the agent runs;
the guide itself needs no skill.

A repository is not trusted with anything that acts on the host. It can add agents by name, installed books by
name, [books by reference](#books-by-reference), its own kits and [takes](#takes), but it cannot set secrets, bindings, AWS profiles, GitHub access, [gear](#gear) or the base. A book it asks
for by a name you have not installed is an error. A repository's kit is a `./` path inside the repository, with no
symbolic links; published kits are refused.

Kits and books can widen a sandbox's network access, send credentials and run commands, so `stage up` uses the
kits a repository adds, the installed books it turns on, and every book fetched by reference, only after you
approve them. It lists each one with
what it does (network rules, credentials, host commands, AWS profiles) and asks. Without a terminal, pass
`--approve-repo-config` after reviewing them. An approval covers that exact content (a local kit's files, a published
kit's digest and arguments, a book's files) and is kept in `~/.scoring-stage/trusted-kits`, one JSON object per
line, so a change asks again. `stage up --plan` lists what needs approving and stops before writing the env file.

`stage approve <repo>` records the same approvals without creating a sandbox, so you can approve a repository once
and let later `stage up` calls, including ones an agent makes through `stage mcp`, run with no flag. It reads the
repository's config as GitHub has it on the default branch, or on `--base B`, shows the same list and asks. It only
runs in a terminal, records nothing unless you answer `y`, and has no flag that answers for you; the MCP tools have
no counterpart. The approval is still for that exact content: a change to a kit, a book or the takes asks again.
What this keeps out is an agent that reaches stage through `stage mcp`, or that runs inside a sandbox. It does not
keep out a process with a shell on your host: the record is a plain file in your home directory, so such a process
can write it, set `STAGE_HOME` to a directory of its own, answer the question through a pseudo-terminal or pass
`--approve-repo-config` to `stage up`. An interrupt at the question removes the copy of the repository it was
reviewing.

Known gap: a book you turn on yourself from a directory, with `--book` or a `[[repos]]` rule, is not reviewed. Its
host commands (such as `secrets` commands) run as code on your host, with whatever the book's files say after your
last `git pull`. Name books [by reference](#books-by-reference) instead: every fetched book is approved by content,
whoever named it. Turn on books from a directory only from repositories whose main branch is protected and reviewed.

### Books by reference

A book can be named by reference instead of by directory, wherever a book is named: `books` in your config, a
repository's `books`, and `--book`.

```text
github.com/example-org/books//backend/go@v1.2.0
github.com/example-org/books//backend/go@<a full 40-character commit>
```

Before `//` is a GitHub repository, after it the book's directory in that repository, and after `@` a tag or a full
commit. Branches and short commits are refused, so a book never changes without you choosing it. stage fetches
with your own git credentials, as it does a repository for `stage up`, so a private books repository works
wherever `git fetch` does.

Versions belong to each book, not to the repository. stage looks a tag up first as the book's own tag, its directory
then the version (`backend/go/v1.2.0` for the reference above), and only then as the plain tag `v1.2.0`. Tag a
books repository the way Go tags a module in a subdirectory: give each book's release a tag prefixed with its
directory, so releasing one book does not give every other book a new version. A plain tag is the fallback that
covers every book without a tag of its own at that version. When neither tag exists, the error names both. The
version in a reference never contains `/`; the prefix comes only from the directory.

`books` in your config is either the list shown above, which still works unchanged, or a table that gives each book
a short name:

```toml
[books]
go = "github.com/example-org/books//backend/go@v1.2.0"
mine = "~/Code/my-books/mine"                      # a directory works here too, and is never locked
```

A repository's config can then ask for `books = ["go"]`, or give a full reference itself. A short name cannot be
another book's name, and two books with the same name are an error wherever they come from.

- **Lock.** The first time a reference is used, stage resolves its tag and records the reference, the commit, a
  fingerprint of the book's files and the fingerprint's scheme in `~/.scoring-stage/stage.lock`. Later runs fetch
  that commit and refuse content that does not match. `stage up` adds entries and never changes one, so a tag moved
  upstream does not change your book. A repository can commit `.scoring-stage/stage.lock` in the same format. For a
  reference it holds and yours does not, stage fetches the repository's commit without resolving the tag, checks it
  and copies the entry to yours. Where the two disagree, the run stops, names both, and says which command settles
  it.
- **Cache.** Only the book's directory is kept, read-only, in `~/.scoring-stage/books/<fingerprint>/`; nothing else
  from the repository stays on your machine. A book with a symbolic link or a submodule, a file over 1 MiB, more
  than 8 MiB or more than 1,000 files is refused. With the book cached, `stage up` needs no network for it, and
  checks the cached files against the fingerprint each time. Reading your config, as `stage list`, `stage hall`
  and `stage mcp` do, never fetches.
- **Includes.** A book's `includes` lists other books that apply whenever it does: references, or `./` and `../`
  paths. In a fetched book a relative path names a book in the same repository at the same commit, and is locked
  as that commit (`github.com/example-org/books//backend/observability@<commit>`); it cannot leave the repository.
  In a book from a directory it names a directory. Each included book is approved on its own, and counts as the
  repository's when only a repository's book reaches it. Includes that form a cycle are an error. A book reached
  twice at one version applies once; at two versions it is an error naming both include paths. The usual rule
  holds across includes: two books that set the same secret, binding, region or default profile differently are
  an error. An include chain is at most 8 books long, and includes reach at most 50 books in one run; past either
  limit stage stops before fetching more and names the chain. `stage book update` locks and asks about what a book
  includes, and `stage book lock` also locks what the repository's books include.
- **Arguments.** Wherever a book is named, in your config's `books`, a repository's `books` or a book's `includes`,
  the entry can be a table that also sets the book's kit arguments:

  ```toml
  books = [{source = "github.com/example-org/books//backend/go@v1.2.0", args = {go = {go = "1.26.4"}}}]
  ```

  - `args` is keyed by the name of a kit's directory in the book, then by the argument. Each value is a string.
  - The kit must declare the argument with a `pattern`, and the whole value must match it. An unknown kit or
    argument, an argument without a pattern, or a value that does not match is an error before stage asks for
    approval or creates a sandbox.
  - A book's own value for an argument, set in its `kits` entry, is a default that whoever names the book can
    replace within the kit's pattern; the kit's default applies to the rest. A book author who means a value as a
    limit narrows the kit's pattern instead.
  - The same book named in two places gets the arguments of both, and a plain naming adds none. One argument given
    two values is an error naming both places.
  - `--book` takes no arguments.
  - The approval covers the book together with its arguments, and the prompt lists each argument with where it came
    from, so a change to one asks again. `stage book update` and `stage book lock` approve the book without the
    arguments your config or a repository gives it, so the first `stage up` with them asks once more; a book they
    reach through an include is approved with the arguments that include sets.
  - Arguments a repository sets are always asked about, even for a book you turned on yourself with `--book` or a
    `[[repos]]` rule, and managed settings' `repo_kits = "deny"` refuses them. Arguments from your own config, or
    from includes in your own directory book, are not asked about, as the rest of your config is not.
  - The lock is unchanged: it records the reference and the book's content, which arguments do not change. A book
    named plainly behaves as before, and its earlier approvals and lock entries still hold.
- **Commands.** `update` and `lock` run only in a terminal, and callers through `stage mcp` cannot use them.
  - `stage book list` shows each locked book with its commit, whether it is cached, its short names and which
    cached books include it, the references in your config not fetched yet, books that a cached book includes but
    your lock does not hold yet, and cached books your lock does not name.
  - `stage book prune` lists, then removes, cached books your lock does not name and any partial fetch.
  - `stage book update [NAME|REF]...` is the only command that changes an entry in your lock. With no names it
    covers every reference in your config. It fetches the tag again, says plainly when the tag moved (with the old
    and new commit), shows what changed in what the book does, and asks. Only then does it write the lock entry and
    the approval together. If nothing changed it says so and asks nothing; a decline or a failure partway changes
    nothing.
  - It also follows the book's `includes`, and theirs, in the same run. An included book your lock already holds
    stays at that commit; one it does not hold is fetched at its version. Each included book you have not approved
    is shown with what it does and asked about in the same question as the book. The lock entries for the book and
    every book it includes are written together with the approvals. A book that is itself unchanged still gets
    its includes locked and asked about, so a bare `stage book update` catches an include that a newer version
    added. To move an included book whose tag moved, name its reference: `stage book update <its reference>`.
  - `--to VERSION` moves one reference to another tag or commit, and changes that one quoted value in your
    `config.toml`, leaving the rest of the file as it was, and drops the old reference's lock entry in the same
    write. If the value is not there exactly once, for example
    because only a repository names it, nothing changes and stage prints the reference to put in by hand.
  - `--from REPO` takes the entry from that clone's `.scoring-stage/stage.lock`.
  - `stage book lock REPO` makes a repository's `.scoring-stage/stage.lock` match yours for every reference its
    config names, on disk in that clone; review it with `git diff` and commit it. `REPO` must be the top level of a
    git checkout. An entry only the repository holds is kept and copied to your lock; an entry is replaced only
    when yours exists and differs. A reference neither lock holds is fetched and approved first.
- **Approval.** Every book fetched by reference is approved by content before it applies, whoever named it: your
  config, `--book`, or a repository naming a book you never installed. The prompt lists what the book does, as it
  does for a repository's books, and one approval covers that content everywhere. stage fetches every reference in
  your config so it can read their `[[repos]]` rules, but asks only about the books that apply. Without a terminal
  the run stops; `--approve-repo-config` approves everything listed, and callers through `stage mcp` cannot approve.
  Managed settings' `repo_kits = "deny"` refuses references a repository names.

Books and both configs are decoded strictly: an unknown key is an error. Two books that set the same
region, AWS default profile, secret or binding differently, or list one Secrets Manager secret under two profiles,
are an error rather than a silent winner. Your config overrides books, except that a Secrets Manager secret your
config lists under a different profile from a book is an error too.

The sandbox's `~/.aws/config` has a `[default]` profile when a default profile is set, or when exactly one profile
is granted and nothing names one, so the `aws` CLI and SDKs work without `AWS_PROFILE`. The default must be one of
the granted profiles; set `default_profile` in your `[aws]` table to choose another. `stage up --aws-profile NAME`
grants a profile from your host AWS config to that one sandbox and makes it the default, over books and your config.

`[aws.secrets_manager]` lists the AWS Secrets Manager secrets a sandbox may read, by exact name, each under a host
profile: `build = ["app/config", "app/db"]`.
- **Exact names only.** Prefixes, wildcards and ARNs are refused, so the approval of a book names every secret it
  lists, and a secret created later is not included. A name may hold 1 to 512 of `A-Z a-z 0-9 / _ + = . @ -`, and
  neither a name nor a profile may start with `-`. An empty table is an error.
- **Profiles.** A profile named only here is not granted to the sandbox, and its credentials stay on your machine.
  Managed `allowed_profiles` and `denied_profiles` apply to it as to a granted profile. A profile that is also
  granted, by `profiles` anywhere or by `--aws-profile`, puts its keys in the sandbox; `stage up` warns about it.
- **Who may list secrets.** Your config, a book and a book's `[[repos]]` entry; a repository's own config cannot.
  A book's approval prompt lists each secret with its profile.
- **Secrets Manager stays closed.** When any of them lists a secret, `stage up` refuses a local kit that allows a
  Secrets Manager host or a pattern that could match one, for every AWS partition's DNS and dual-stack suffix (as
  the AWS SDK for Go lists them). That covers `*.amazonaws.com`, `*.api.aws`, `*`, and a `*` inside a label, such as
  `*-east-1.amazonaws.com`. It also refuses:
  - an entry it cannot read as a host: a URL, an IP address in any form, an empty label or a leading dot;
  - a network policy whose shape it cannot read exactly, down to the keys of each allow entry;
  - a capability type it does not know;
  - a local kit that `extends` another;
  - a global sbx allow rule, even with `--allow-global-policy`.
  Published kits, such as the agents' mixins, cannot be read, so they are not checked.
- **Read through the broker.** The sandbox reads listed secrets through the broker, which reads them on your
  machine with the profile each is listed under. The SDKs and the `aws` CLI find it through `~/.aws/config`: each
  profile and `[default]` get `services = stage-broker`, and `[services stage-broker]` sets `secrets_manager`'s
  `endpoint_url` to the broker's port, 9912. When no profile is the default, `[default]` gets placeholder keys
  that only the broker accepts, so the SDK can sign. The broker answers three calls and refuses every other:
  - `GetSecretValue` for a listed name. An ARN is only another way to name a listed secret: the broker asks AWS
    for the listed name, in the profile's own account, and refuses the answer unless its ARN is the one given;
  - `BatchGetSecretValue` with `SecretIdList`: an unlisted id comes back in `Errors` as `AccessDeniedException`,
    and is not sent to AWS;
  - `ListSecrets`, which lists only listed secrets, in one page. The client's `name`, `description`, `tag-key`
    and `tag-value` filters, `!` negation included, are applied on your machine to the listed secrets; other
    filter keys and `NextToken` are refused.
  An AWS error comes back as its type, with AWS's message kept in the broker's log on your machine, since it can
  name the profile's role and session. The profile must give temporary keys, as for a granted profile. The sandbox's broker token reaches 9912 as
  `Authorization: Bearer`, as on 9911, in place of the SDK's own signature. A broker started by an earlier `stage`
  either does not answer on 9912 or reads the token from another header; `stage up` says to restart it.

A kit that a book adds for its own service declares a `credential@1` entry for that service and names the hosts it is
injected on; the book's `secrets` entry supplies the value for each sandbox, and its `bindings` entry authorises the
service.

### Library

This repository's [`books/`](books) directory is a small library of books that any repository can use by
reference: nobody clones a books repository and nobody defines a short name.

| Book | Installs | Network at install | Network at runtime |
|------|----------|--------------------|--------------------|
| [`books/dotnet`](books/dotnet) | The .NET SDK (channel 10.0) and any extra shared runtimes with `dotnet-install.sh`, and ICU and time zone data from Debian | `deb.debian.org`, `dhi.io`, `builds.dotnet.microsoft.com`, `ci.dot.net` | `api.nuget.org` and `*.nuget.org`, and on port 80 the certificate revocation hosts `dotnet restore` checks: `crl3.digicert.com`, `crl4.digicert.com`, `ocsp.digicert.com`, `crl.sectigo.com`, `s.symcb.com`, `s.symcd.com`, `ts-crl.ws.symantec.com`, `ts-ocsp.ws.symantec.com`, `www.microsoft.com` |
| [`books/go`](books/go) | Go 1.27.3 from go.dev, and `gcc` and `libc6-dev` from Debian so `go test -race` runs | `deb.debian.org`, `security.debian.org`, `dhi.io`, `go.dev`, `dl.google.com`, `proxy.golang.org`, `sum.golang.org` | `proxy.golang.org`, `sum.golang.org`, `storage.googleapis.com` (module archives the proxy serves from Cloud Storage) |
| [`books/python`](books/python) | uv from PyPI in a venv, and Python 3.12 through uv; no compiler | `pypi.org`, `files.pythonhosted.org`, and GET only to `github.com:443` under `/astral-sh/python-build-standalone/releases/download/**` and to `release-assets.githubusercontent.com:443` | `pypi.org`, `files.pythonhosted.org` |
| [`books/claude-ollama`](books/claude-ollama) | Nothing installed; `~/.claude/settings.json` merged at startup to point Claude Code at Ollama on the host, with the `model` argument for every tier | none | `POST /v1/messages` only on `localhost:11434` (the host endpoint), and denies `/v1/**` on `api.anthropic.com:443` and `platform.claude.com:443` |
| [`books/claude-ollama-mixed`](books/claude-ollama-mixed) | Root-owned `claude` wrapper under `/usr/local/share/stage/` leaving `~/.claude/settings.json` on Anthropic while routing `--model ollama` (the `model` argument) and non-Anthropic `--model` tags to Ollama on the host | none | `POST /v1/messages` only on `localhost:11434` (the host endpoint); `claude-mixin`'s Anthropic hosts stay open for frontier `claude` sessions |

None of the books sets a secret, a binding or an AWS profile, and none needs a credential. Their grants add to
those of the sandbox's other kits.

To use one, name it in the repository's `.scoring-stage/config.toml`:

```toml
books = ["github.com/jystringfellow/scoring-stage//books/go@v0.0.1-rc.6"]
```

Then run `stage book lock .` from the top of the checkout, which fetches the book, asks you to approve it and
writes `.scoring-stage/stage.lock`, and commit both files. Everyone who works on the repository then gets the
same commit of the book, and is asked to approve it on their first `stage up`.

A book of your own can include a library book and add only what is yours, such as a private package feed:

```toml
name = "dotnet-private"
includes = ["github.com/jystringfellow/scoring-stage//books/dotnet@v0.1.0"]
kits = ["./kits/feed"]                             # the feed's egress and credential@1
```

`v0.1.0` resolves to the .NET book's own tag, `books/dotnet/v0.1.0`.

The included book is fetched, locked and approved on its own, as [Includes](#books-by-reference) describes, and
its kit applies alongside yours. The .NET kit's guidance tells the agent that NuGet packages come from nuget.org and
any other feed a book in the sandbox allows.

The version is one of this repository's release tags. A release tag covers every book through the plain-tag
fallback (see [Books by reference](#books-by-reference)), so `//books/go@v0.0.1-rc.6` will resolve to that
release once the tag exists. The library is in release tags made after it was added; `v0.0.1-rc.5` and earlier
have no `books/` directory. If one book later needs to move on its own, it can get its own `books/go/<version>`
tag, which stage tries before the plain tag. There are no built-in short names and no default list: a repository
names the full reference, and a book applies only where it is named.

Each kit takes its tool's version as an argument, so one version of a book serves every version of the tool:

| Book | Kit | Argument | Default | Accepts |
|------|-----|----------|---------|---------|
| `books/go` | `go` | `go` | `1.27.3` | `major.minor` or `major.minor.patch` |
| `books/python` | `python` | `python` | `3.12` | `major.minor` or `major.minor.patch` |
| `books/dotnet` | `dotnet` | `sdkChannel` | `10.0` | `major.minor` |
| `books/dotnet` | `dotnet` | `runtimes` | none | space-separated `runtime:channel` pairs, such as `aspnetcore:8.0` |
| `books/claude-ollama` | `claude-ollama` | `model` | `llama3.2` | Tool-capable Ollama model names, such as `llama3.2`, `gemma4:e4b` or `muse-local` |
| `books/claude-ollama-mixed` | `claude-ollama-mixed` | `model` | `llama3.2` | Default tool-capable Ollama model tag used when `claude` is launched with `--model ollama`, such as `llama3.2`, `gemma4:e4b` or `muse-local` |

Set them where the book is named (see Arguments under [Books by reference](#books-by-reference)); a book named
without them uses the defaults. A repository that needs the .NET 11 SDK and the ASP.NET Core 8 runtime:

```toml
books = [{source = "github.com/jystringfellow/scoring-stage//books/dotnet@v0.1.0", args = {dotnet = {sdkChannel = "11.0", runtimes = "aspnetcore:8.0"}}}]
```

A book that includes the .NET book can set them in its `includes` entry the same way. A repository can name the
.NET book as well, with the arguments it alone needs, and gets those together with the including book's. One
argument given two values is an error, so a shared book should leave unset any argument, such as `runtimes`, that
repositories need to set differently.

Python builds can be downloaded only during installation; change the argument and recreate the sandbox when
another version is needed.

The `claude-ollama` and `claude-ollama-mixed` books both need Ollama on the host before the sandbox
starts: a tool-capable model pulled (`ollama pull <model>`, or an alias such as `ollama create
muse-local --from <model>`, since Claude Code sends tool definitions on its turns), and
`OLLAMA_NO_CLOUD=1` so inference stays local. Keep Ollama on its default `127.0.0.1:11434` loopback
bind: `localhost` inside the sandbox is the sandbox, not the host, and sbx forwards
`host.docker.internal:11434` to the host's loopback listener the way it does for the stage broker's;
binding `0.0.0.0` on a shared network would expose Ollama's unauthenticated HTTP API to other machines.
On the host endpoint both kits allow only `POST /v1/messages`, so Ollama's native `/api` endpoints,
including model management, stay unreachable. Pick one book per sandbox depending on whether `claude`
itself should be local-only or mixed:

- **`books/claude-ollama` (local-only `claude`, proxy-blocked Anthropic `/v1/**`):** At container
  startup, after `claude-mixin` seeds its own hooks and permissions, the kit merges the host Ollama URL
  and model defaults into `~/.claude/settings.json` and denies `/v1/**` on `api.anthropic.com:443` and
  `platform.claude.com:443`. Do not list `~/.claude/settings.json` as [gear](#gear): gear is copied after
  `sbx env create` returns and replaces the merged file until the sandbox next restarts. The `model`
  argument sets the defaults the kit writes; a launch's `--model` flag overrides them without rebuilding
  the sandbox, while the tier aliases stay at the book's model for subagents. Codex, Copilot and
  Antigravity keep their own inference endpoints, so an ensemble can pair local `claude` chairs with
  frontier chairs on the other agents while guaranteeing at the proxy that `claude` cannot spend
  Anthropic credits.
- **`books/claude-ollama-mixed` (frontier Anthropic `claude` and local Ollama `claude` side by side):**
  Leaves `~/.claude/settings.json` and `claude-mixin`'s Anthropic egress and credentials intact, and
  installs a root-owned wrapper around `claude`. Invocations with no `--model` or an Anthropic model
  (`claude-*`, `opus`, `sonnet`, `haiku`, `fable`, `opusplan`, `default`, including `[1m]` suffixes) run
  against Anthropic as usual; invocations with `--model ollama` (resolved to the book's `model`
  argument), `--model ollama:<tag>` or any non-Anthropic `--model` tag (such as `llama3.2` or
  `gemma4:e4b`) run that process against `http://host.docker.internal:11434` with its tier defaults set
  to the chosen local model and `CLAUDE_CODE_OAUTH_TOKEN` removed from the child environment (and
  nested Anthropic `claude` calls spawned from an Ollama session scrub those `ANTHROPIC_*` overrides so
  `claude-mixin`'s login applies again). That lets
  one orchestrator run seat frontier `claude` chairs and local `claude` chairs (for example
  `claude_code:km-claude:ollama` or `claude_code:km-claude:gemma4:e4b` in kapellmeister) in the same
  sandbox without modifying CAO. Because Anthropic stays open for the frontier chairs, routing between
  Anthropic and Ollama in a mixed sandbox is per-invocation wrapper config rather than a proxy boundary
  (see [Limitations](#limitations)); do not combine both books in one sandbox, since `claude-ollama`'s
  `/v1/**` deny wins.

With `books/claude-ollama`, the kit's `/v1/**` deny refuses Anthropic API calls at the proxy, while a
host-wide deny for Anthropic's domains would block `claude-mixin`'s own provisioning, so non-`/v1` paths
that `claude-mixin` allows remain reachable (see [Limitations](#limitations)). On a machine with no
Anthropic login where you also want stage to omit the `anthropic` binding from new env files alongside
`books/claude-ollama`, pair the book with an empty `bindings` override in your own config:

```toml
books = ["github.com/jystringfellow/scoring-stage//books/claude-ollama@v0.1.0"]

[agent.claude]
kit = "docker.io/sbx/claude-mixin:2.1.319"   # keeps claude-mixin; claude-ollama denies Anthropic /v1/**
bindings = {}                                  # omits anthropic from new env files; does not alter egress
```

Clearing `bindings` stops stage from writing the binding for new sandboxes; a binding an earlier
plain-claude sandbox already merged into sbx's `credentials.yaml`, or a global `anthropic` OAuth secret
passed through `--allow-global-secrets`, stays in sbx until removed as described under
[Global credential bindings](#one-time-setup), and `claude-ollama`'s `/v1/**` deny is what refuses
Anthropic API calls at the proxy in either case. Leave `bindings` intact for `books/claude-ollama-mixed`
so frontier `claude` sessions keep their Anthropic credential.

What has been run: the Python book ran in a sandbox, given by path, on 2026-11-13. The Go book has not been run in
a sandbox as a book. Its kit is the one this repository's own `.scoring-stage/config.toml` names. The .NET book has
not been run in a sandbox from this repository. Both `books/claude-ollama` and `books/claude-ollama-mixed` ran end to
end in sandboxes, given by path with a `model` argument, on 2026-12-21 against a loopback Ollama on the host, passing
`tests/acceptance.sh` (with `books/claude-ollama-mixed` answering both frontier Anthropic and local host-Ollama
prompts on `claude` in the same sandbox). None has been used by reference in a sandbox;
[VERIFICATION.md](VERIFICATION.md) lists what is still to run.

### Writing a kit

A book's or repository's kit is a directory whose root holds exactly one descriptor (`.yaml`, `.yml` or
`.json`). Beside it may sit only:
- documentation: `README`, `LICENSE`, `NOTICE`, `CHANGELOG`, `AUTHORS` or `CONTRIBUTING`, bare or with `.md` or
  `.txt`, in any case;
- `.gitignore`, `.gitattributes`, `.gitkeep`, `.editorconfig`, and the `.DS_Store` and `Thumbs.db` files that
  Finder and Explorer leave;
- a `files/` directory, which holds everything else the kit carries and which stage does not read.

stage refuses any other file, any other directory and any link at the root, by name and without reading it,
because it cannot tell whether another file declares something; the kit specification lets a Dockerfile carry a
descriptor too. A kit with a companion `<stem>.dockerfile` recipe, a script at its root, a second descriptor or a
subdirectory is refused, and the message says to move the file under `files/`. Names must be ASCII.

An editor's swap or backup file (`.tool.yaml.swp`, `tool.yaml~`, `#tool.yaml#`) or an AppleDouble file (`._tool.yaml`)
at the root is refused while it is there, with a message saying to close the editor or delete the file. stage does
not accept these unread, since one can carry a descriptor's extension. stage also refuses a descriptor with a line
that is only `# kit:` (with `#` at the start of the line), which is how a Dockerfile opens a descriptor block; a
comment with text after the colon, or an indented one, is fine. The same rules apply to your own local kits
when Secrets Manager secrets are listed.

[`books/go/kits/go/go.yaml`](books/go/kits/go/go.yaml) is a small kit to start from. Two things
about the sandbox have caught kits in use; both come from one kit's notes and have not been checked again for
this README:

- **Install Python tools with pip in a venv, not with uv.** uv aborts on the sandbox's 16 KB memory pages.
  `python3 -m venv <dir>` and that venv's `pip install` work.
- **Start a long-running server from a `startup` command inside a `tmux` session.** A process started straight
  from the hook has no terminal; one started with `tmux new-session -d -s <name> <command>` gets a full terminal
  environment from the tmux server. Set `TERM`, `SHELL` and `LANG` first, and guard with `tmux has-session` so a
  second start does not fail. The kit has to install `tmux`. Like everything else in the sandbox, the server stops
  when the sandbox does, and the `startup` command runs again on the next start.

The [Python book's kit](books/python/kits/python/python.yaml) installs uv from PyPI in a venv and uses it to
install the selected Python version. It ran in a sandbox on macOS on 2026-11-13
([VERIFICATION.md](VERIFICATION.md)); it has not been checked against the 16 KB-page warning above on any other
host.

## Managed settings

An administrator can limit what every user, book and repository on a machine may choose with a managed settings
file, much like Claude Code's `managed-settings.json`. stage reads it from:

| Platform | Path |
| --- | --- |
| macOS | `/Library/Application Support/scoring-stage/managed.toml` |
| Linux | `/etc/scoring-stage/managed.toml` |
| WSL | `/etc/scoring-stage/managed.toml`, and `C:\ProgramData\scoring-stage\managed.toml` (read as `/mnt/c/ProgramData/...`) so Windows device management can supply it |

stage on Windows runs inside WSL. When more than one file exists, each can only narrow the others. Every key is
optional, and an unknown key is an error:

```toml
allowed_agents = ["claude", "copilot"]   # only these agents
denied_agents = ["agy"]
repo_kits = "deny"                       # "ask" (default) or "deny": refuse kits and books a repository asks for
copy_logins = []                         # agents whose logins may be copied between sandboxes
allow_global_policy = false              # refuse stage up --allow-global-policy
allow_gear = false                       # refuse gear: no user files are copied into sandboxes

[aws]
allowed_profiles = ["dev-*", "sandbox"]  # glob patterns a granted profile must match
denied_profiles = ["*prod*", "*admin*"]

[github]
allowed_modes = ["fine-grained", "none"] # GitHub modes users may choose; [] allows none
app_client_id = "Iv23li..."              # the only GitHub App app mode may use
```

`[github] allowed_modes` limits the modes in `[github] mode`, and `stage setup --github` refuses any other mode
before saving anything. A managed file without `allowed_modes` adds no constraint, so the lists of the files that do
set it decide. When managed settings are in place but none sets `allowed_modes`, only `fine-grained` and `none` are
allowed: an administrator has to list any other mode, such as `"gh"`, to allow it. When exactly one mode is
allowed and the user has not chosen one, stage uses it without asking. An empty list allows no mode, so `stage up`
refuses every sandbox.

`[github] app_client_id` pins the GitHub App that app mode uses. Users then need no `app_client_id` of their own; one
that differs from the pin is ignored with a warning, and a saved login for any other app is refused, so
`stage github token` stops handing its tokens to sandboxes. Managed files that pin different apps are an error.
Without a pin, users under managed settings can point app mode at any app, and only stage's read-only installation
check stands between them and an app that can write; `stage setup` warns when `allowed_modes` allows `"app"` without
a pin, and when a pin is set but app mode is not allowed.

`allow_gear = false` refuses [gear](#gear): `stage up` refuses while the user's config lists any, and
`stage setup` warns. Other commands still run, so existing sandboxes can be shipped, taken from and removed.
Without the key gear is allowed, and a `false` in any managed file wins. It is all or nothing; managed settings
cannot allow some paths and refuse others.

`stage setup` shows the managed settings in effect and warns about a managed file or directory that is not owned by
root or that its group or others can write. A managed file stage cannot read stops stage rather than being skipped. They only
restrict, so they guard against mistakes and record policy; a user with administrator rights on the machine can
still remove the file.

Agent policy covers the agents stage puts in a sandbox: agents named anywhere, and Docker's agent mixins
(`sbx/*-mixin` on any registry or mirror) wherever they appear, including as plain kits. While either agent list is
set, an agent given as a kit reference stage does not recognise is refused. It cannot
stop a kit's setup commands from installing an agent CLI by other means; what stops that agent from working is the
sandbox's egress to its vendor.

## What is verified

`go test ./...` runs every command against fakes, so it shows what stage asks sbx, git and GitHub to do, not what
they then do. [VERIFICATION.md](VERIFICATION.md) records what has been checked against a live sbx or GitHub, when,
and what has not been run live yet.

## Limitations

- **A sandbox keeps the secrets it was created with until something refreshes them.** sbx provisions a sandbox's
  secrets when `stage up` creates it, and `stage up` refuses a sandbox that exists. The secrets from your logins
  are run again every 30 minutes; a secret without a `refresh` in your config, or one in a sandbox created before
  this setting, keeps its first value until `stage secrets refresh <slug>`. That command can set again only sbx's
  own services; a book's own secret needs `stage down` and `stage up`.
- **MCP cancellation does not roll back sandbox changes.** It cancels job waits and synchronous exec; commands such
  as up, put, take and down finish their existing command paths. Closing input cancels waits and exec, then drains
  those command paths before exit, so an unresponsive child can delay shutdown. A client timeout alone does not
  stop up; inspect `stage list` and clean up with `stage down` when needed. Killing a synchronous exec's host sbx
  client may leave its command running in the sandbox.
- **MCP put depends on the client's working directory.** Sources must resolve beneath the server's starting
  directory, including through symlinks; put refuses all sources if that directory is the home directory or an
  ancestor of it (including `/`). The credential-location guard is still a fixed list, not a secret scan. Start
  the server in the intended project directory.
- **MCP restricts the tools it offers.** A client with host shell permission can invoke stage's command line
  directly. Tool restrictions do not remove that separate permission. The tools were checked against a live sbx
  through the stdio protocol ([VERIFICATION.md](VERIFICATION.md)); a real MCP client was not used.

- **The empty kit scaffold needs a live check.** `stage init`'s spec v3 mixin with `capabilities: []` passes
  stage's repository-kit checks. A live sbx run of that scaffold, and `stage up` against an init-written config,
  have not been verified; the maintainer must check them on the host.
- **The Python book, guide and skill need live checks.** Tests validate the book and its declared grants, and
  keep the guide and README in sync; they do not run the kit's install hooks or an agent using the skill.
  Check Python downloads and discovery as the unprivileged user, PyPI installs and the refusal of unrelated
  hosts on a live sandbox. The reported success of uv in a sandbox conflicts with the 16 KB-page warning under
  [Writing a kit](#writing-a-kit); this example has not resolved that conflict.
- **Books run code on your host.** A book's secret commands run on your machine as you, before the sandbox exists.
  The checks on books stop them from rebinding stage's credentials (agent, sbx built-in, GitHub and broker) and catch
  mistakes. They cannot stop a book whose secret runs a command such as `gh auth token` and whose own kit injects
  the result on a host the book controls. Approve a fetched book only after reading what it does, and turn on books
  from a directory only from protected repositories whose changes are reviewed; see the known gap under
  [Configuration and books](#configuration-and-books).
- **Some ways of fetching a book from github.com need a live check.** Tests fetch books from local repositories
  standing in for GitHub. Fetching from a private github.com repository was checked by full commit on 2026-11-22
  and by a book's own lightweight `<directory>/<version>` tag on 2026-11-23 ([VERIFICATION.md](VERIFICATION.md));
  the plain-tag fallback, an annotated tag, and a tag moved on github.com have not been.
- **Any kit can send any bound credential anywhere.** A kit that declares a credential for a service with a global
  sbx binding gets that secret injected on whatever hosts the kit names. That holds for published kits you add to
  your own config and for Docker's agent mixins that stage pins in its agent table, which are trusted by design.
  Add only kits you trust as much as stage itself. Books and repository configs may use only local kits, which stage
  checks.
- **A binding plus a global secret is standing risk outside stage.** If a service has a global sbx secret,
  including agent sign-ins such as `anthropic` or `openai`, any kit run under a plain `sbx run` can redirect it.
  `stage setup` lists these as `global secret set`.
- **`[bindings]` domains do not limit where a credential is injected.** A binding authorises a service; kits decide
  the hosts. Treat the domains as documentation, not as a boundary.
- **sbx stops a sandbox 30 seconds after its last session ends or disconnects.** A session is a `stage shell`, `stage exec` or
  `sbx exec`. Work left running in the background inside the sandbox, such as under `nohup` or a detached `tmux`,
  stops with it. Use `stage exec --detach` for long work: its host holder keeps a session open until the command
  ends.
- **A sandbox's disk can fill, and stage only reports it.** `stage list` shows disk use for running sandboxes it has
  a task for (also through the MCP `list` tool), as the fuller disk's percentage, with both disks in `--json`, and `stage job wait` shows it for the job's sandbox when that is
  running; both warn at 90%. Nothing watches between those commands and the MCP `job` tool does not report it.
  `stage up --disk 40g` sets the size of the sandbox's root disk (`/`, 20 GB by default in sbx 0.51, and where
  installed tools, caches and the agent's home go) as `sandboxOptions.rootSize` in the env file; it takes whole
  gigabytes only, applies when the sandbox is created, and the MCP `up` tool does not offer it. The repository
  is on its own 50 GB disk and `/var/lib/docker` on a 10 GB one, and stage has no option for either. `stage list` asks the running sandboxes at the same time and gives each
  10 seconds, leaving out the ones that do not answer. The figures come from `df` inside the sandbox, which is
  untrusted: stage prints a row only when its mount is `/`, the repository's directory or a directory above it,
  and at most two rows.
- **What `stage list` shows from inside a stage is what the stage says.** The agent there can write anything: fake a
  CAO server, change what `df` or `tmux` print, or leave a session looking idle. stage bounds, escapes and checks the
  shape of what it reads, but cannot check that it is true. It sees only CAO's terminals on the ports in `cao_ports`
  (`9889` unless you set it) or that a provider reports, and its own jobs: an agent run by hand in `stage shell`
  without CAO, or a CAO server on a port nothing names, is not listed. A provider's activities are its own account
  of its work; stage checks their shape, not that they match the sessions it read.
- **A read can start a stage that has just stopped.** stage reads only stages `sbx ls` shows running, but `sbx exec`
  starts a stopped sandbox, so a stage that stops in the moment between the two is started again and stops 30
  seconds after the read. sbx has no exec that leaves a stopped sandbox alone. The window is wider when reads wait
  their turn behind slow ones, four at a time, and the script cannot tell a sandbox it has just started from one
  that was running. If the host's 10 seconds run out,
  the script inside can go on for a few more seconds before its own deadline ends it.
- **A disappeared job holder means a lost job.** A killed holder or a host restart releases its file lock; without
  a recorded result, stage reports `lost`, never success or still running. Output saved so far remains readable.
  Stage cannot tell whether the in-sandbox command stopped; a killed holder may leave the sbx client and command
  running. Host sleep can interrupt sbx too; no reconnection or restart is attempted. If sbx reports an exit,
  stage records that status; if the holder disappears, the result is lost.
- **A job keeps the host from idle sleep only, and only where the host has a tool for it.** Each holder runs
  `caffeinate -i` on macOS, or `systemd-inhibit` on Linux when it is installed, for as long as its job runs, so the
  host stays awake until the last job ends. Closing a laptop's lid, choosing Sleep, or a low battery still puts
  the host to sleep, and other hosts get no assertion. A job that hangs keeps its holder, and so the host, awake
  until you run `stage job stop`. That a held assertion keeps a real job alive through a long
  idle period still needs a live check.
- **Job stop ends the host sbx client.** Whether this also stops its command inside a real sandbox, and whether
  sbx passes through every command status, still needs a live check. A stopped job does not prove the sandbox's
  command is gone. Job output is merged, untrusted stdout and stderr, capped at 1 GiB.
- **Starting jobs and down are not serialized.** A job started after down's running-job check can lose its output
  when down removes the task. Do not start new jobs while removing their sandbox.
- **`[sandbox] max_total_memory` budgets non-stopped `stage-*` caps only.** It counts the configured memory cap of each
  `stage-*` sandbox whose status is not `stopped` rather than live memory use, and does not account for stopped
  sandboxes (which sbx can restart on `stage exec` or `stage shell`), non-stage sbx sandboxes, or other host processes.
  When a non-stopped `stage-*` sandbox has no recorded cap in its `task.json` or `sbxenv.yaml`, admission fails closed
  (or waits with `--wait` until it stops or is removed). `[sandbox]` defaults and budget admission have run only against
  fakes.
- **The protected-path check does not see an older version restored.** `ship` checks what the sandbox's commits
  change from where they meet the branch on GitHub. A commit built on an older commit of that branch keeps the
  workflow files as they were there, which a push of the new branch then runs, without a change for `ship` to refuse.
- **The ship record can miss a push.** A ship is written to the task after the push returns, and the list reaches a
  take only when `stage down` or `stage take` keeps one. It misses a ship when:
  - the push was interrupted after GitHub accepted it, or the record could not be written (ship warns);
  - two ships finish their writes at the same instant, or a ship pushes while `stage down` is copying takes;
  - the task has no takes, the sandbox has nothing to take or is already gone, or `--discard-takes` was given: the
    task is deleted and its ships with it.

  A ship is recorded without its pull request when `gh` does not print one in the task's repository, for example a
  second `--pr` to a branch that already has one. The same commit shipped twice is recorded twice.
- **Do not run `sbx env rm --prune-bindings` on stage sandboxes.** Bindings are shared, and pruning one sandbox's
  bindings removes the service's binding for the whole machine. `stage down` never passes it.
- GraphQL writes are not refused. They share `POST /graphql` with reads, so only the token's permissions stop
  them: nothing does in `gh` mode, and stage cannot see a fine-grained token's permissions.
- `app` mode's check sees installation permissions only. An app's account permissions (on your own user) do not
  appear there, and GraphQL can use them.
- agy's Google sign-in is a token file inside the sandbox that the agent can read. With `copy_logins`, every
  sandbox with agy holds a live copy.
- [Gear](#gear) is copied into the sandbox as files the agent can read, and stage does not look inside them. The
  refused credential locations are a fixed list that guards against mistakes; a secret kept anywhere else,
  written into a config file you list, or reached by a hard link, goes in. Gear arrives after kit install commands have run, and is not
  refreshed while the sandbox lives. The copy has run only against fakes.
- AWS keys from the broker enter the sandbox and stay usable until they expire, up to about 12 hours, even after
  `stage down`.
- `[aws.secrets_manager]` closes Secrets Manager to the sandbox's kits; it does not limit what a profile can read. A
  profile also granted, by `profiles` in any book or your config or by `--aws-profile`, puts its keys in the
  sandbox, and any open host that reads secrets for those
  keys reaches unlisted ones; Systems Manager's `GetParameter` on `/aws/reference/secretsmanager/<name>` is one.
  The list is a boundary only when no open host can read secrets for the sandbox's keys. A profile named only in
  `[aws.secrets_manager]` gives the sandbox no keys. stage checks local kits only, so a published kit that opens
  Secrets Manager is not refused.
- A secret's value reaches the sandbox once it is read, and stays there. The broker limits which secrets can be
  read, not what the agent does with a value. The broker's log names the sandbox, the call and the listed secrets,
  never a value.
- The broker's Secrets Manager endpoint has run only against fakes; see VERIFICATION.md.
- stage reads a kit's one root descriptor and refuses other files at its root (see [Writing a kit](#writing-a-kit)).
  It does not read `files/`. If sbx found a descriptor somewhere under `files/`, stage would not see it; nothing
  shows that sbx looks there.
- Bindings are shared by every sandbox. One written for a sandbox stays after `stage down` and approves that service
  for all sandboxes; a sandbox gets a value only from its own secret or a global sbx secret. `stage up` refuses a
  global `github` secret, and stops on any other global secret unless `--allow-global-secrets` is passed.
- Only sbx can keep a global secret out of a sandbox. sbx has no option to create a sandbox without its global
  secrets, and it stores OAuth sign-ins only globally, so `--allow-global-secrets` is the only way to run an agent
  signed in that way. `stage up` checks when it creates a sandbox; a global secret added later reaches running
  stages, as `stage list --json` and the hall show. stage also names any other global entry in that listing, such
  as a custom secret or registry credential, but only global service secrets have been seen in a live listing.
- The push refusal covers HTTP on ports 443 and 80. A kit that allows SSH or another port to a git host opens a
  push path the proxy does not refuse.
- Deny-all egress limits where data can go, not what goes there: an agent can send what it can read to any host
  its kits allow, including its vendor's API.
- `stage up` checks the global sbx policy only when it creates a sandbox. Allow rules added later widen running
  sandboxes, and so does approving a refused host when sbx offers to, which happens outside stage's view.
- A credential the proxy injects can do anything it permits on its bound domains. stage restricts methods and paths
  only for GitHub: a book's binding, such as a package feed token, is added on every method, so the sandbox can
  publish or write wherever that credential allows.
- With the `copilot` agent, the `copilot` secret is your gh login (`gh auth token`), in every GitHub mode,
  `fine-grained` and `app` included. The proxy adds it only on Copilot's hosts (`api.githubcopilot.com`, its
  `individual`, `business` and `enterprise` variants, and `copilot.github.com`). Whether any of them accepts that
  token for more than Copilot is unverified.
- stage's defaults are named by tag, not digest: the base `docker.io/sbx/shell:1.1.0` and the agent mixins
  (`claude-mixin:2.1.319`, `codex-mixin:0.167.0`, `copilot-mixin:1.0.86`, `antigravity-mixin:1.0.0`). A tag can be
  repointed without stage noticing.
- A take is whatever the sandbox chose to put at the listed paths, up to 1 GiB each time. Treat kept files as
  untrusted input: do not run them, and do not feed them to an agent without reading them. `stage down` deletes
  the task but never its takes, so `~/.scoring-stage/takes/` grows until you clear it.
- On a host file system that ignores case, a take with two names that differ only by case stops the copy.
- `books/claude-ollama` denies `/v1/**` on `api.anthropic.com:443` and `platform.claude.com:443` rather than blocking
  those hosts outright, because a host-wide deny blocks `claude-mixin`'s own provisioning. Non-`/v1` paths that
  `claude-mixin` allows on Anthropic's hosts remain reachable from the sandbox (and receive a global `anthropic`
  OAuth secret when `--allow-global-secrets` is passed alongside an `anthropic` binding in `credentials.yaml`),
  though `CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1` keeps Claude Code itself off them during normal turns.
- `books/claude-ollama-mixed` leaves `claude-mixin`'s Anthropic egress and credentials active so frontier `claude`
  sessions and host-Ollama `claude` sessions can run side by side in one sandbox. Routing between Anthropic and host
  Ollama is per-invocation `--model` wrapper logic rather than a proxy boundary: a process in the sandbox that calls
  Anthropic directly, invokes `/usr/local/bin/claude.stage-real`, or passes an Anthropic `--model` name still reaches
  Anthropic. Nested Anthropic `claude` calls spawned from an Ollama session scrub the wrapper's Ollama `ANTHROPIC_*`
  overrides and fall back to `claude-mixin`'s on-disk login, because the wrapper does not stash caller
  `CLAUDE_CODE_OAUTH_TOKEN` or `ANTHROPIC_API_KEY` environment values in the Ollama process. Use `books/claude-ollama`
  when Anthropic `/v1/**` must be refused at the proxy.
- A book's approval covers the files in its directory. Files its host commands read, and kits it uses from outside the
  directory can change without asking again.

## Development

```
go test ./...                                # unit tests with fakes; see VERIFICATION.md
tests/acceptance.sh <slug> [granted] [other] # checks a live sandbox made with stage up
```

[docs/design.md](docs/design.md) records why the tool is shaped this way; [VERIFICATION.md](VERIFICATION.md) records what was checked live.

### Releasing

Push a `vX.Y.Z` tag on `main` (`git tag v0.1.0 && git push origin v0.1.0`). The release workflow
(`.github/workflows/release.yml`) rejects a tag that is not `vX.Y.Z` with an optional `-suffix`, and a tagged
commit that is not on `main`. A build job with read-only permissions then runs the tests, builds the four archives
with the tag as `stage version` and writes `SHA256SUMS`. A separate release job attests the archives and creates
the GitHub release with generated notes. A tag with a hyphen, such as `v0.1.0-rc.1`, makes a prerelease. See
[VERIFICATION.md](VERIFICATION.md) for its runs.

The build job also renders the Homebrew formula from `packaging/homebrew/scoring-stage.rb.tmpl` and the
`SHA256SUMS` it wrote, and fails if a placeholder is left; CI renders it with dummy values on every change. After
the release, a `homebrew` job commits the formula to `Formula/scoring-stage.rb` in
[jystringfellow/homebrew-tap](https://github.com/jystringfellow/homebrew-tap) as "scoring-stage <tag>", only if it
changed. It pushes with a token minted for that run from a GitHub App installed on the tap, through
`actions/create-github-app-token`, for the tap alone and with Contents write and nothing else. Set the App's client
ID as the repository variable `PUBLISHER_APP_CLIENT_ID` and its private key as the repository secret
`PUBLISHER_APP_PRIVATE_KEY`. The tap's commit is authored as the App's bot, `<app-slug>[bot]`. If the tap's
default branch has a ruleset requiring pull requests, the App needs a bypass entry on it, or the push is refused.
The job has no permissions of its own on this repository, and the token reaches git only through a credential
helper in its environment, never on a command line. Without the variable or the secret the job says it is
skipping the tap and succeeds. A prerelease tag publishes the formula too, so the tap follows the newest tag.

The tag and `main` checks catch mistakes, not a malicious writer: a tag push runs `release.yml` as it exists at
the tagged commit, so anyone who can push a tag can also change the checks. The real controls are branch
protection on `main` and a tag ruleset that limits creating, updating and deleting `v*` tags to admins.
`SHA256SUMS` detects corruption, not tampering.

## License

Apache License 2.0; see [LICENSE](LICENSE).
