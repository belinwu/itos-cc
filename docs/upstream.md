# Upstream sources

itos-cc is a separate implementation of ideas from Robert C. Martin's tools (see the README). This
file records what each survey read, so the next one starts from these commits and reads only what
came after. A survey is read-only: it recommends, and the person decides before anything is ported.
Recommendations that are worth taking become ideas in `tasks/work-items.yaml`, named in each survey.

## Where the next survey starts

Last survey: 2026-12-03. Earlier surveys: 2026-10-21 (its SHAs are in the ideas it added) and
2026-11-08 (left no record, so 2026-10-21 was the start of this one).

| Repository | Read up to | Date |
| --- | --- | --- |
| unclebob/crapper | `fdd0c01387e4211c74b23c2cdd11c06d90883838` | 2026-11-26 |
| unclebob/mutator | `264dc965fa79b60942018143e7e323b517635a69` | 2026-11-26 |
| unclebob/dryer | `ad371d460854b937039410d2c3889a4da94a753a` | 2026-11-25 |
| unclebob/scrap | `f793b28906d3c60e30b128e1ec08df6269a72b13` | 2026-03-17 |
| unclebob/clj-mutate | `cea397da5b10b27372e36b6764728c952058e802` | 2026-09-19 |
| unclebob/uml-viewer | `ad6c36d964ef4dab07623ab98122d72010ecb5a6` | 2026-11-10 |
| unclebob/agnesse | `091a89c470236e942264fd1fd6b5a02a85834011` | 2026-11-24 |
| unclebob/Acceptance-Pipeline-Specification | `accaa33d503340c56513ef387258f8da929ba902` | 2026-06-12 |
| unclebob/negative-test-experiment | `faf9df06f381883349650de4f0037a77f5e297af` | 2026-08-17 |
| unclebob/swarm-forge | `f4f5fbcae0de6f7dcc26e82400334227647cfdb2` | 2026-09-04 |

The 2026-10-21 survey read mutator `a5a0cb8` and clj-mutate `1256a01`.

## Survey of 2026-12-03

### Language coverage

Upstream now covers Clojure, Java, Go, TypeScript, Rust, Python and, since 2026-11-25, Swift.
itos-cc covers TypeScript/JavaScript, Python, Kotlin, Dart and Go. The gaps are Java (already the
idea `java-support`), Rust and Swift. Recommendation: skip Rust and Swift until a project that
needs them asks; Java stays as it is.

### The four sources

Since 2026-10-21 crapper, mutator and dryer changed almost only for Swift. scrap and clj-mutate
have no new work (scrap none; clj-mutate two commits since `1256a01`, both about snapshot
bookkeeping for differential runs: `c8c0eed`, `cea397d`). Skipped: itos-cc keeps its own snapshots.

| Source | Change | In itos-cc | Recommendation |
| --- | --- | --- | --- |
| crapper `10c4e43`..`25d6812` (11-25/26) | Swift function CRAP, SwiftPM and Xcode coverage via llvm-cov | No Swift | skip |
| crapper `c757ec7` (11-10), mutator `830ec7e` | Go coverage found by module import path, so a nested module whose name differs from its folder is not scored 0% | `internal/coverage/coverage.go` matches a profile path by its longest tail under the project, then by unique shared tail; it fails only when two files tie (same name, same tail) | skip; revisit if a tie is ever seen |
| crapper `6fd92c4` (10-21) | Python coverage for top-level modules | Not checked against a top-level Python module; the shared tail matcher is the likely cover | skip; check if a Python project scores 0% |
| mutator `b521594`..`4fea247` (11-24/26) | Swift mutation sites, workers, Xcode asset catalogs | No Swift | skip |
| mutator `4fea247` (11-26) | A worker that fails on the unmutated copy is not counted as a kill; the run stops like a failed baseline | The pool's `InProject` run reruns a failed worker baseline in the project, so a worker that cannot run is not a kill | already there |
| mutator `0136cf5` (11-24) | Skip test directories only at the root or under `src/test`, so production fixtures named `test` are mutated | itos-cc skips `testdata` at any depth and recognises test files by file name, not by a `test` folder | already there (different rule, same fix) |
| mutator `29afb42` (11-18) | Retry worker cleanup when Gradle writes after the client exits | Worker cleanup is owned by the pool and runs on a done context (`Close`) | skip; revisit if a Gradle run leaves copies behind |
| dryer `a37f7d1`..`4cef423` (11-25) | Swift comparison, normalisation and test-file skipping | No Swift | skip |

### The newer repositories

- **agnesse** (FitNesse fork for agents: Markdown pages with Slim tables, JSON results, MCP).
  Java and Slim fixtures, a wiki as the test store. itos-cc's acceptance tests are Gherkin files
  in git, which already is a page-per-example store the agent edits and reads. Nothing to take
  except the shape of its run result (one JSON document per run, colours as pass, fail, ignored),
  which `tests report` (slice-87) already covers. Skip.
- **Acceptance-Pipeline-Specification** (feature file, JSON IR, generated entry points, example-value
  mutation). Closest to the tests work. For slices 85-87: its split between a neutral core and
  per-project adapters is the shape slice-86 already has, and its generator metadata with an
  implementation hash (a stale generated test is detected by hash, not by date) is worth a look
  when the adapters are written. Two parts are worth taking as new ideas: mutating the values in
  Gherkin `Examples` tables and running the scenarios to see whether they fail
  (`mutation-gherkin-examples`), and a report of repeated, near-duplicate and possibly synonymous
  step text in feature files (`dry-gherkin-steps`, next to `scrap-gherkin`). Take both.
- **uml-viewer** (Quil UML viewer fed by crap4clj and clj-mutate snapshots). It added a Go scanner
  on 2026-11-10; its metrics join by namespace and function name, as itos-cc's graph does. Worth
  taking: it paints a dependency red when it points from a higher level to a lower one (the
  Dependency Rule), so a layering mistake shows on the graph (`graph-dependency-rule`). Its
  what-if proposals and the agent link are not worth taking now.
- **negative-test-experiment** (eight Hunt the Wumpus runs: three-laws TDD, test-last, one function
  then test, or no tests, each with CRAP off or on, then mutation to grow a second suite). Findings:
  CRAP at 4 or below mostly splits functions and adds tests without changing behaviour; a project
  with no tests passed acceptance anyway, so acceptance alone does not judge the unit tests;
  mutation still found survivors in every run. It supports running crap and mutation together
  and gives nothing to build. Skip.
- **swarm-forge** (agents in git worktrees and tmux sessions, handoffs by commit, a dashboard).
  Orchestration, outside what itos-cc measures. One rule to remember: it asks to split a module that
  mixes jobs, not to chase a mutation-site count. Skip.

### Ideas added

`mutation-gherkin-examples`, `dry-gherkin-steps`, `graph-dependency-rule`.
