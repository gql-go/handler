# Contributing to handler

Thank you for helping. This project only works as a community effort, and
every kind of contribution counts: reporting a bug, reviewing a pull request,
answering a question or sending code.

The rules every change follows, for people and AI agents alike, are in
[AGENTS.md](AGENTS.md). Read it before your first pull request; this document
covers the process around it.

## Asking and reporting

- **Questions and ideas** go to
  [GitHub Discussions](https://github.com/orgs/gql-go/discussions).
- **Bugs, differences from the GraphQL over HTTP specification and feature
  requests** go to
  [issues](https://github.com/gql-go/handler/issues/new/choose), using the
  templates.
- **Security problems** are reported privately; see the
  [security policy](https://github.com/gql-go/.github/blob/master/SECURITY.md).

For a large change, open an issue first and agree on the design there. It saves
you from writing code that cannot be merged, for example because it would
change the behaviour of existing code without an opt-in.

## Development

You need Go at the version in `go.mod` or newer.

```sh
git clone https://github.com/<you>/handler
cd handler
go test ./...
```

[AGENTS.md](AGENTS.md#build-and-test) lists the commands CI runs. To work
against a local copy of [`gql-go/graphql`](https://github.com/gql-go/graphql),
clone both side by side and run `go work init ./graphql ./handler` in the
parent folder; do not commit the `go.work` file.

## Pull requests

1. Fork the repository and create a branch from `master`.
2. Make the change with tests. Keep the pull request focused on one change.
3. Run `go vet ./...` and `go test ./...`.
4. Open the pull request with a [Conventional Commits](https://www.conventionalcommits.org/)
   title, such as `fix: accept application/graphql-response+json`. Pull
   requests are squash-merged, so the title becomes the commit message.
5. Fill in the template, including the compatibility section.

Before the first push of your branch, and before each later push, review your
change against the [code review rules](AGENTS.md#code-review-rules); when an AI
agent wrote it, have a separate agent session do the review. State the result of
the review in the pull request description. PR-Agent, an automated reviewer,
reviews a pull request from a fork when a maintainer comments `/review` on it,
and one from a branch of this repository when it is opened or marked ready for
review; its comments are suggestions. A maintainer reviews and approves before
merging. Reply to each comment with a change or a reason.

## Bringing a pull request from graphql-go

Pull requests that were left open on `graphql-go/handler` are welcome here.
Keep the original commits, so their authors keep the credit:

```sh
git remote add upstream https://github.com/graphql-go/handler
git fetch upstream pull/<number>/head:upstream-pr-<number>
git switch -c port-<number> master
git cherry-pick <commits>
```

Replace the `github.com/graphql-go/...` import paths with `github.com/gql-go/...`
in a separate commit, link the original pull request in the description, and
say whether you are its author. These pull requests get the
`port-from-upstream` label and are rebase-merged instead of squash-merged,
which keeps every original commit.

## Code of conduct

Everyone taking part in gql-go follows the
[Contributor Covenant](https://github.com/gql-go/.github/blob/master/CODE_OF_CONDUCT.md).
Report unacceptable behaviour through the form linked there; reports can be
anonymous.

## Governance

How decisions are made and how contributors become maintainers is described in
[GOVERNANCE.md](https://github.com/gql-go/.github/blob/master/GOVERNANCE.md).
