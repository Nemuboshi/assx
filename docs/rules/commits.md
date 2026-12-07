# Commit rules

This repository follows [Scoped Commits](https://scopedcommits.com/). The
commit-msg hook (`tools/commitmsg`) enforces the subject shape:

`<scope>: <lowercase description>`

## Subject

- `scope` names the subsystem, area, or module. Use the package, folder, or
  feature name, such as `lint`, `semantic`, `renderer`, `lsp`, `cli`, or `docs`.
- Put the scope first. A commit is not `fix(lint): …` or `feat: …`; it is
  `lint: …`.
- Prefer one scope. For several areas, use the broader scope that contains
  them, or list the scopes with commas.
- Use `treewide` when the commit changes the whole tree.
- Name the result, not the activity. Keep the description imperative and
  concrete.
- A ticket can follow the scope in parentheses:
  `auth (PROJ-123): fix the login bug`.

## Body and trailers

- Add a body only when the subject cannot carry the reason. Separate it from
  the subject with one blank line.
- Put metadata in trailers, one per line. Use `Refs:` or `Jira-Ticket:` and the
  identifier.
- A merge commit and a revert commit keep the format that Git generates.

## Limits

- Do not generate a changelog from the commit log. A commit log serves
  contributors; a changelog serves users.
- Do not edit an old subject to change its meaning. Rewrite it only to fit this
  format.

The hook checks the shape only. Scope choice and subject quality stay a review
call.
