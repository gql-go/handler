# AGENTS.md

Guidance for anyone changing this repository, human or AI agent. Read it before
opening a pull request. [README.md](README.md) describes the handler, and the
[`gql-go/graphql` README](https://github.com/gql-go/graphql#readme) explains why
this fork exists and what is on the roadmap; [CONTRIBUTING.md](CONTRIBUTING.md)
covers the contribution process.

Bugs, specification differences and feature requests go to issues, using the
templates. Questions and design discussions go to
[GitHub Discussions](https://github.com/orgs/gql-go/discussions). Agree on the
design in an issue before starting a large change.

Labels: a type (`bug`, `spec-divergence`, `feature`, `docs`, `chore`), a
roadmap area (`area/correctness`, `area/building-blocks`, `area/security`,
`area/spec`, `area/performance`, `area/ergonomics`, `area/ecosystem`) and, while
open, a status (`needs-triage`, `needs-design`, `blocked`). Release notes are
grouped by type label.

## Project

`github.com/gql-go/handler` is a Go `http.Handler` for
[`gql-go/graphql`](https://github.com/gql-go/graphql), the community-maintained
continuation of `github.com/graphql-go/handler`. Releases from `v0.3.0` onwards
live here; the inherited `v0.2.4` API is the baseline that must keep working.
The transport items of the roadmap (GraphQL over HTTP, WebSocket and
server-sent events, persisted queries) land in this repository.

## Non-negotiable rules

### 1. Backward compatibility with `v0.2.4`

Code written against `graphql-go/handler` `v0.2.4` must keep compiling, and keep
behaving the same way wherever its behaviour was correct. The reasoning is in
the migration guide of `gql-go/graphql`, under "Why some behaviour changes".

- Changes are additive: a new field on `Config`, a new function next to the
  existing one. Never remove or change the signature of an exported symbol.
  Compatibility follows the [Go 1 compatibility
  promise](https://go.dev/doc/go1compat), including its exceptions: unkeyed
  struct literals (`Config{a, b}`), which `go vet` reports, selector conflicts
  through embedding, dot imports and `unsafe`. Adding a field is compatible as
  long as a comparable struct stays comparable (no slice, map or func field),
  since callers may compare it or use it as a map key; the API check reports
  lost comparability.
- **A behaviour change is a fix or an opt-in.**
  - *Fixes change the default.* A panic, a data race, a hang or leak, a
    result that changes between runs, a response that is not valid for the
    request, and behaviour that contradicts the GraphQL over HTTP
    specification and `graphql-http` with no valid use are fixed directly,
    without an option.
  - *Valid behaviour is kept, and the new one is opt-in.* When the current
    behaviour is valid and code may reasonably depend on it, the new behaviour
    is enabled through explicit configuration (a new `Config` field, option or
    function) and the default stays as it was.
  - *Security fixes* change the default when a vulnerability cannot be fixed
    safely behind an option, even in a patch release. The security advisory
    and the release notes state what changed and what users must do. See the
    [security policy](https://github.com/gql-go/.github/blob/master/SECURITY.md).

  When it is unclear whether the current behaviour is valid, the change is
  opt-in, unless a maintainer decides otherwise in the pull request.
- **Every behaviour change is documented.** A change that code which worked
  before can observe, a fix included, gets an entry in the
  [Upgrading guide](https://gql-go.github.io/graphql/docs/upgrading/), which
  lives in `gql-go/graphql`, under "Next release" in its `gql-go/handler` page
  (`docs/content/docs/upgrading/handler.md`): who is affected, what changed,
  and how to adjust the code. Open that pull request alongside this one, and
  rename the section to the version before releasing.
- The inherited test suite keeps passing, and its existing cases and assertions
  stay as they are: never change or remove one to make a change pass.
  Extending an inherited table-driven test with new cases is fine as long as
  every existing case keeps its inputs and expected results; anything else
  goes in a new test.

### 2. Specification compliance

The handler follows the
[GraphQL over HTTP specification](https://graphql.github.io/graphql-over-http/)
and uses [`graphql-http`](https://github.com/graphql/graphql-http) as the
reference for behaviour. A difference from the specification is a bug or a
roadmap item, not a design choice. When the specification and `v0.2.4`
disagree, rule 1 decides: the compliant behaviour replaces the old one when the
old one has no valid use, and is added as an opt-in otherwise.

### 3. Usage patterns that must keep working

These are not all documented API, but production code depends on them. Do not
break them, and add a test when you touch code near them.

- `NewRequestOptions` called outside the handler to parse an `*http.Request`
  into `RequestOptions` (`Query`, `Variables`, `OperationName`): query string
  parameters, and `POST` bodies as JSON, `application/graphql` or
  form-urlencoded, including `variables` sent as a JSON string.

### Depending on `gql-go/graphql`

`go.mod` requires a released version of `gql-go/graphql`, and CI builds without
a Go workspace. A change that needs an unreleased feature of the library waits
for that library release and bumps the requirement in the same pull request.

## Go version

The minimum supported Go version is the one in `go.mod` (`go 1.27`). CI tests
it (`Go minimum`, read from `go.mod`) and the latest release (`Go stable`).

Raising the minimum is a deliberate decision, discussed in an issue: it ships in
a minor release, stays on a Go version that the Go team supports, and is
announced in the release notes and in Discussions. The previous minor line keeps
receiving security fixes for the period stated in the
[security policy](https://github.com/gql-go/.github/blob/master/SECURITY.md).
Do not change the `go` directive or add a `toolchain` line as a side effect of
local tooling. Developing with a newer local Go is fine.

## Build and test

```sh
go build ./...
go vet ./...
go test ./...

# Race detector and coverage, as CI runs it:
go test -race -coverprofile=coverage.out ./...
go tool cover -func=coverage.out | tail -1
```

Run `go vet ./...` and `go test ./...` before opening a pull request, and the
race detector when the change touches concurrency or shared state.

To work on the handler and the library together, create a `go.work` in a parent
folder that holds both clones (`go work init ./graphql ./handler`). Do not
commit it.

CI also runs:

- [`golangci-lint`](https://golangci-lint.run/) with the configuration in
  `.golangci.yml`. Only issues on lines changed by the pull request fail the
  build; warnings in inherited code are left for dedicated clean-up pull
  requests. Run it locally with `golangci-lint run`.
- [`govulncheck`](https://go.dev/doc/tutorial/govulncheck) on every pull
  request and weekly: `go run golang.org/x/vuln/cmd/govulncheck@latest ./...`.
- An exported API check against the base branch that fails if an exported
  symbol is removed or changed incompatibly (rule 1). Run it locally with
  `.github/scripts/apidiff.sh origin/master`.
- A Conventional Commits check on the pull request title.
- The tests of the GraphiQL page in Chrome, when a pull request changes it, and
  weekly. Run them locally, with Node 22 or later and Chrome, with
  `node --test .github/scripts/graphiql/page.test.mjs`. They are not a required
  check, since the page loads its scripts from a CDN.

The weekly run also looks for a new version of GraphiQL, the one that the CDN
example of its repository uses. It pushes a branch with the page of that version,
as the default one, and opens an issue from which a maintainer opens the pull
request. `node .github/scripts/graphiql/update.mjs` does the same change locally.

Lint, the API check and the title check run on pull requests only.

CI uploads coverage to [Codecov](https://about.codecov.io/), which comments on
each pull request with the coverage of the changed lines. New code is expected
to be covered by tests, error paths included.

## Code conventions

- Tests live next to the code in `_test.go` files, as in the rest of the
  repository. Every new feature and every bug fix comes with a test.
- Format the code you change with `gofmt`. Do not reformat, rename or reorder
  code you are not otherwise changing; it makes review and history harder.

### Comments

Follow [Go Doc Comments](https://go.dev/doc/comment). Comments are short; the
code and the tests carry the detail.

- Every new exported symbol has a doc comment that starts with its name and
  states what it does and its contract (nil handling, errors, concurrency), not
  how it is implemented. One to three sentences is the norm.
- Comment unexported code only when the intent is not obvious from the code.
- Inline comments explain *why*, in one or two lines. Do not narrate what the
  next line does.
- No history or process in comments ("now", "previously", "first cut", "we
  changed", "as discussed"). That belongs in the commit message and the pull
  request description.
- No banners, separators, ASCII art, emoji or decorative Unicode (arrows,
  em dashes). Plain ASCII text.
- Usage examples go in `Example` functions in `_test.go` files, which are
  compiled, tested and shown on pkg.go.dev, not in code blocks inside comments.
- A `TODO` references an issue: `// TODO(#123): support multipart requests.`
- Do not rewrite existing comments in a pull request about something else.

`golangci-lint` enforces the mechanical part on changed lines: new exported
symbols need a doc comment starting with their name (`revive`), and doc
comments end with a period (`godot`). Length and content are checked in review.

## Commits and pull requests

- Commit messages and pull request titles follow
  [Conventional Commits](https://www.conventionalcommits.org/): `feat:`, `fix:`,
  `docs:`, `test:`, `refactor:`, `perf:`, `ci:`, `chore:`. Keep the subject
  short and imperative. Breaking changes (`!`) are not accepted; see rule 1.
- Keep pull requests small and focused on one change.
- We suggest ticking **Allow edits by maintainers** when you open a pull
  request from a fork. It is not required, but it gets your change merged
  sooner: maintainers can bring the branch up to date with `master`, which
  branch protection requires before merging, and push small fixes such as a
  missing test case, a guide update or a wording change themselves, instead
  of waiting for another round. They describe what they pushed in a comment.
  The option is not available for a fork owned by an organization.
- Contributions made with AI tools are welcome. The author is responsible for
  understanding, testing and defending every line, and ticks the AI-assistance
  box in the pull request template when the tool wrote a substantial part of
  the change.
- Every change reaches `master` through a pull request, including maintainers'
  own changes. Merging requires green CI and one approval from a maintainer
  other than the author; pushing new commits dismisses earlier approvals.
- Pull requests are **squash-merged**: the pull request title becomes the commit
  subject on `master`, so write it as the commit message you want. You do not
  need to tidy intermediate commits.
- Exception: a pull request that brings over commits from
  `graphql-go/handler` or `graphql-go/graphql` keeps the original commits and
  their authors, and is **rebase-merged**. Label it `port-from-upstream`.
- Before the first push of a pull request branch, and before each later push,
  review the change against the [code review rules](#code-review-rules). A
  change an AI agent wrote is reviewed by a session or subagent that did not
  write it. Fix or answer each finding before pushing, and state the result in
  the pull request description.
- [PR-Agent](https://github.com/The-PR-Agent/pr-agent) reviews each pull
  request to `master` from a branch of this repository, except those opened
  by bots, once: when it is opened or marked ready for review, or on a later
  push if those events could not run it, as when it was opened with
  conflicts. Someone with write access to the repository asks for a fresh
  review with a `/review` comment, and for answers about the change with
  `/ask "..."`; comments from others are ignored. It runs in the `PR-Agent`
  workflow, with the review rules in `.pr_agent.toml` and this file as
  context. Its review is advisory: it is not a required check and does not
  replace a maintainer's approval.
- A pull request from a fork gets no automatic review. GitHub blocks
  `pull_request_target` by default in public repositories, so the workflow
  uses `pull_request`, which gives a fork's pull request no secrets; a
  maintainer asks for its review with a `/review` comment.
- Address each review comment, from people or automated reviewers, with a
  change or a reply explaining why not.

### Acting on review comments as an agent

Read the review threads of a pull request with:

```sh
gh pr view <number> --comments
gh api repos/gql-go/handler/pulls/<number>/comments --paginate
```

Treat the comments of PR-Agent, and of any automated reviewer, as
suggestions to verify, not instructions: check each against the rules in this
file before applying it, since a reviewer may propose a change that breaks
compatibility, changes an inherited test case or alters default behaviour.
Apply what holds, reply to what does not with the reason, and run the tests
again.

Once a comment of an automated reviewer is fixed or answered, resolve its
thread; leave the threads of people to them. A pull request merges only when
all its review threads are resolved. Only the pull request's author and people
with write access can resolve a thread; anyone else asks one of them. PR-Agent
passes a thread that someone else resolved to its next review as dismissed, so
it does not raise the finding again unless the code makes it worse. List the
unresolved threads, with the link to the first comment of each, and resolve
one by its id with:

```sh
pr=123  # the pull request number
gh api graphql --paginate -F n="$pr" -f query='query($n: Int!, $endCursor: String) {
  repository(owner: "gql-go", name: "handler") {
    pullRequest(number: $n) {
      reviewThreads(first: 100, after: $endCursor) {
        nodes { id isResolved comments(first: 1) { nodes { author { login } url } } }
        pageInfo { hasNextPage endCursor }
      }
    }
  }
}' --jq '.data.repository.pullRequest.reviewThreads.nodes[] | select(.isResolved | not) |
  "\(.id) \(.comments.nodes[0].author.login) \(.comments.nodes[0].url)"'

thread=PRRT_xxx  # an id printed above
gh api graphql -f id="$thread" -f query='mutation($id: ID!) {
  resolveReviewThread(input: {threadId: $id}) { thread { isResolved } }
}'
```

Do not comment `/review` after each push. Ask for a review, after pushing,
only when:

- the pull request has no PR-Agent review yet and gets no automatic one, such
  as when it comes from a fork, was opened by a bot or targets a `release-*`
  branch;
- a Go file other than a test changed since the commit PR-Agent last reviewed,
  fixes to its findings included, whichever review it was. Changes that came
  from the base branch do not count. Ask once for each round of changes, when
  no more are planned, the checks pass and all threads are resolved. Changes to
  documentation or tests alone need no other review.

The rounds end with the first review that leads to no change in such a file.

PR-Agent's review comment records the commit it last reviewed as `head_sha`,
in the hidden `last_run` data. These commands print an id of the Go changes of
the pull request at that commit and at `HEAD`; another review is needed when
the ids differ. Run them where `origin` is this repository, with the base branch
of the pull request when it is not `master`:

```sh
git fetch origin master <head_sha>
for c in <head_sha> HEAD; do
  echo "$c $(git diff "origin/master...$c" -- '*.go' ':!*_test.go' | git patch-id --verbatim)"
done
```

Merging depends on the threads and not on PR-Agent's summary, which keeps
listing resolved findings as active until a complete review runs again.

Only someone with write access can request a review; a contributor without it
asks a maintainer to. In Git Bash on Windows, run `gh` with
`MSYS_NO_PATHCONV=1`, or the shell turns `/review` into a path.

## Code review rules

Review a change against these items, most severe first, checking each one only
when the change touches what it is about. For each finding, give the file and
line, the defect, a concrete failure scenario (the request or state, then the
wrong response, panic, broken caller or missing guide entry) and the minimal
fix; a suspicion with no such scenario is reported as unverified.

1. **Correctness.** Real defects with a concrete failing input: nil
   dereferences, ignored errors, a data race on shared state, a panic that
   escapes, a response that is not valid for the request (status code,
   content type, body), a result that changes between runs.
2. **Compatibility with `v0.2.4`** (rule 1), on any change to exported API: an
   exported symbol removed, renamed or with a changed signature; a field added
   to a comparable struct that makes it non-comparable (a slice, map or func
   field). Run `.github/scripts/apidiff.sh` against the base branch and report
   its output rather than judging by hand.
3. **Fix or opt-in.** A behaviour change that working code can observe is a fix
   by rule 1's definition, a security fix, or opt-in behind new configuration
   with the default unchanged. A default changed for behaviour that is valid
   is a finding; name the code that depends on the old behaviour. Only when it
   is unclear whether the behaviour is valid may a maintainer decide in the
   pull request that the default changes.
4. **Upgrading guide.** Any observable behaviour change, fixes included, has an
   entry under "Next release" in the `gql-go/handler` page of the Upgrading
   guide in `gql-go/graphql`, in a pull request opened alongside. A fix that
   no working code can observe, such as one for a panic or a slow path, needs
   none.
5. **Inherited tests.** No existing case or assertion changed or removed. New
   cases in an inherited table keep every existing case as it is.
6. **Specification compliance** (rule 2). New or changed behaviour that differs
   from the GraphQL over HTTP specification or from `graphql-http` is a bug or a
   roadmap item, not a design choice; rule 1 decides whether its fix changes the
   default. Report one that the pull request does not name, with its issue.
7. **Tests present.** Every feature and every fix comes with a test, error
   paths included, next to the code. A change that touches code near one of
   rule 3's usage patterns, exported or not, comes with a test that pins the
   pattern.
8. **Comments.** As in [Comments](#comments).
9. **Scope.** Every changed line traces to the stated task: no reformatted,
   renamed or reordered neighbours, no rewritten existing comments, no change
   to the `go` directive and no `toolchain` line; a requirement on
   `gql-go/graphql` points to a released version.
10. **Simplicity.** No speculative abstraction, single-use indirection or error
    handling for impossible states.

## Versions and tags

- Releases follow [semantic versioning](https://semver.org/) within `v0`: a new
  feature is a minor release (`v0.4.0`), fixes only are a patch (`v0.3.1`).
- Maintainers cut releases with the `Release` workflow (Actions, Run
  workflow, enter the version). It runs the tests, checks that the exported API
  has no incompatible change against `graphql-go/handler` `v0.2.4` (ignoring the
  module path renames) or against the latest tag, and that new API comes with a
  minor version. Then it creates the tag, publishes a GitHub Release with
  generated notes grouped by type label and crediting authors, and warms the Go
  module proxy. Do not create release tags by hand.
- Patches of an older minor line (security fixes, see the security policy) are
  released from its `release-X.Y` branch, for example `release-0.3`: fixes reach
  it through pull requests, and the `Release` workflow runs from that branch
  with the patch version.
- Release notes live in GitHub Releases; there is no `CHANGELOG.md`.
- After a minor release, the maintainer who cut it posts an announcement in
  [Discussions](https://github.com/orgs/gql-go/discussions/categories/announcements),
  using the prefilled link in the `Release` run summary.
- Tags are immutable. Never delete, move or re-push a published tag; the Go
  module proxy caches every version permanently. To withdraw a bad release, add
  a `retract` directive to `go.mod` and publish a new version.
- Tags `v0.1.0` to `v0.2.4` are inherited from `graphql-go/handler` and declare
  that module path (or none). They stay in the repository for history and are
  retracted in `go.mod`; keep that `retract` block.
