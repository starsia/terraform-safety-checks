# tf-plan-check

A command-line tool that inspects a Terraform plan (as JSON) and flags
dangerous changes — like destroying a database — before `terraform apply`
runs. Written in Go as a Go-fundamentals / concurrency practice project.

## Quick terraform crash course

Reference: https://developer.hashicorp.com/terraform/tutorials/aws-get-started/install-cli

Login with:
```bash
aws login
```

Generate a plan:
```bash
terraform plan -out=plan.bin
```

Convert it to JSON:

Windows:
```powershell
terraform show -json plan.bin | ConvertFrom-Json | Select-Object -ExpandProperty resource_changes | Select-Object -First 1 | ConvertTo-Json -Depth 10
```

macOS/Linux:
```bash
terraform show -json plan.bin > plan.json
```

(This will eventually be a single command — the tool itself will shell
out to `terraform plan` and `terraform show -json` for you, see
"Planned" below.)

## Usage

```bash
# Check ./plan.json in the current directory
go run check.go

# Check several directories (each containing a plan.json) concurrently
go run check.go testdata/*

# Override a failing check (CI/local escape hatch)
go run check.go -f testdata/*
```

| Flag     | Default | Meaning |
|----------|---------|---------|
| `-f`     | `false` | exit `0` even if findings were reported |
| `-mode`  | `chan`  | `seq` (one at a time), `chan` (goroutines + channel), or `mutex` (goroutines + mutex-guarded slice) |
| `-delay` | `1s`    | simulated `terraform plan` time per directory (stand-in until the tool shells out to real Terraform) |

Exit code reflects the result — nonzero means "a rule fired and no
override was given" (or a directory couldn't be read/parsed), which is
what you'd gate a CI step on.

### Dummy fixtures

`testdata/` holds four fake Terraform "layers" with hand-written
`plan.json` files, so the tool can be exercised without creating real
(and expensive) infrastructure:

| Directory           | Planned change                         | Expected |
|---------------------|----------------------------------------|----------|
| `testdata/database` | delete an `aws_db_instance`            | flagged  |
| `testdata/cache`    | replace (delete + create) an ElastiCache replication group | flagged  |
| `testdata/network`  | delete a VPC and subnet                | ok       |
| `testdata/app`      | create an EC2 instance, no-op S3 bucket | ok       |

### Sequential vs. concurrent timing

With the default 1s simulated delay per directory, against the four
fixtures:

| Mode    | Time for 4 dirs |
|---------|-----------------|
| `seq`   | ~4.0s           |
| `chan`  | ~1.0s           |
| `mutex` | ~1.0s           |

Sequential time is the *sum* of every directory's wait; concurrent time
is roughly the *slowest single* directory, because all the waits overlap.

```bash
go run check.go -mode=seq testdata/*
```
```bash
go run check.go -mode=chan testdata/*
```
```bash
go run check.go -mode=mutex testdata/*
```

## What it does

1. Reads a Terraform plan that has already been converted to JSON
   (`terraform show -json plan.bin > plan.json`).
2. Unmarshals it into a small set of Go structs covering the fields we
   care about (`resource_changes[].address`, `.type`, `.change.actions`).
3. Runs a list of independent **rules** against every resource change in
   the plan. Each rule is a plain function:

   ```go
   type Rule func(ResourceChange) *Finding
   ```

   A rule returns `nil` if nothing is wrong, or a `*Finding` describing
   the problem. Rules are stored in a slice (`var rules = []Rule{...}`)
   so adding a new check later means writing one function and appending
   it — no changes to the run loop.
4. Collects every non-nil `Finding` and decides the process exit code:
   - no findings → exit `0`
   - findings, no `-f` flag → exit `1` (fails the check / CI step)
   - findings, `-f` flag passed → exit `0`, with a warning printed
     (an explicit, visible override — the "break glass" escape hatch,
     rather than a silent one)

## Rules implemented so far

| Rule                    | Flags when...                                            | Severity |
|--------------------------|-----------------------------------------------------------|----------|
| `ruleNoDestroyDatabase` | a resource of a known database type (`aws_db_instance`, `aws_rds_cluster`, `aws_dynamodb_table`, etc.) has `"delete"` in its planned actions | High |
| `ruleWarnOnReplace`     | *(planned)* a resource is being replaced (destroy + create) rather than updated in place | Medium |

A further planned rule flags security groups that open `0.0.0.0/0` to
the world — that one needs to inspect `change.after` rather than just
`change.actions`, so it's scoped as a stretch item.

## Planned: running Terraform directly, and concurrency

The project currently reads a pre-generated `plan.json`. The next phase
wires the tool directly into `terraform`, and adds concurrency for
checking multiple directories at once:

1. **Run Terraform from Go.** Use `exec.CommandContext` (not plain
   `exec.Command`) to shell out to `terraform plan` and
   `terraform show -json`, so the invocation can be cancelled by a
   timeout or Ctrl+C rather than hanging indefinitely. Arguments are
   passed as a string slice (`[]string{"plan", "-out=plan.bin"}`), not
   a single shell string — Go's `exec` package talks to the OS process
   API directly, bypassing the shell entirely, which avoids
   shell-injection risk and ambiguous quoting.
2. **Check multiple directories concurrently.** *(Done — see Usage.)*
   Each directory (e.g. each Terraform "layer" in a layered, S3-backend
   setup) is an independent unit of work — one goroutine per directory,
   synchronized with a `sync.WaitGroup`. Results come back either over a
   channel or into a slice guarded by a `sync.Mutex`; both are
   implemented (`-mode=chan` / `-mode=mutex`) to compare the patterns.
3. **Timeouts and cancellation.** Each directory's check gets its own
   `context.WithTimeout`, and the whole run responds to Ctrl+C via
   `signal.NotifyContext`, so a hung or slow `terraform plan` in one
   directory can't block or hang the whole tool.
4. **Concurrency limit (stretch).** An unbounded goroutine-per-directory
   fan-out would issue that many simultaneous `terraform plan` calls,
   which can trip cloud API rate limits. A worker pool or
   `errgroup.SetLimit` caps how many run at once.

## Design decisions worth discussing

- **Rules as a slice of functions, not a big `if`/`else` chain.** Each
  rule is pure — same input always gives the same output, no shared
  state — so each one is independently unit-testable with a
  table-driven test, and adding a new rule never touches existing ones.
- **`*Finding` (pointer) as a rule's return type**, so "no finding" can
  be expressed as `nil`. A `(Finding, bool)` return would avoid pointers
  altogether; `*Finding` was chosen here for simplicity and because a
  `Finding` is only ever constructed on the "something's wrong" path.
- **An explicit `-f` flag instead of an interactive y/n prompt.** The
  tool is meant to run the same way locally and in CI — a blocking
  stdin prompt would hang in a CI runner with no terminal attached, so
  the override has to be something that can be passed as an argument.
- **Terraform state and concurrency don't conflict**, because `plan` is
  read-only: it reads existing state and any cross-layer
  `terraform_remote_state` outputs, but writes nothing. Running `plan`
  concurrently across layers is safe as long as each layer has its own
  state file (its own S3 key / lock) — which is the normal shape of a
  layered Terraform setup. If two directories shared a state file,
  Terraform's own state locking would serialize them regardless.
- **Why concurrency helps here at all**: `terraform plan` is I/O-bound
  — almost all of its time is spent waiting on AWS API calls, not
  using CPU. Goroutines that are blocked on I/O don't consume a core,
  so running many of them at once doesn't require many cores; it mainly
  cuts wall-clock time (and, on a billed-by-the-minute CI runner, cost)
  by overlapping all that waiting instead of doing it sequentially.
- **Channel vs. mutex for collecting results.** The channel version
  shares no memory between goroutines — workers only send values — which
  is the idiomatic Go approach and lets results be handled as they
  arrive. The mutex version is simpler when all you need is one list at
  the end, which is all this tool needs. Both perform the same here,
  because the work is waiting on I/O, not contending for the lock.
- **Why the result channel is buffered** (`make(chan Result, len(dirs))`):
  the main goroutine calls `wg.Wait()` before reading from the channel.
  If the channel were unbuffered, every worker would block on its send,
  never reach `wg.Done()`, and the program would deadlock.
- **Results arrive in nondeterministic order** in the concurrent modes,
  since goroutines finish whenever they finish. Sorting by directory
  before printing would make output stable if that mattered.
- **Goroutines over OS threads for the per-directory fan-out**: an OS
  thread's default stack is on the order of 1–8MB depending on the
  platform; a goroutine starts at about 2KB and grows as needed. For
  "one unit of concurrency per directory," goroutines scale to far more
  directories than spawning a raw OS thread per directory ever would.

<!--
## Testing

- Each rule function is tested in isolation with table-driven tests —
  a slice of `{name, input ResourceChange, want *Finding}` cases run
  through a single `t.Run` loop — so adding a new test case for a rule
  is one line in a table, not a new test function.
- `go test -race ./...` is run to catch data races once concurrency
  (goroutines + shared result slice/mutex) is introduced.
- `go vet` is run as a basic correctness lint before considering a
  rule or the CLI flow "done."
-->

# TBA
- Allow cancellation using context as time.Sleep() may block.
- Put a limit using semaphores.
- Make main thinner
- Sort results by dir before printing to make output stable.