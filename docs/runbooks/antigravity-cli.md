# Antigravity CLI setup

Runbook for the Google Antigravity CLI (`agy`) as the third agent tool of the
repository, next to Claude Code and OpenCode (R-023 and R-024 in
`specs/001-governance/spec.md`). It covers what the tool reads from the
repository and the permission rules that each team member pastes into the
global settings.

The guard and the signed commit are what protect the files. The rules below
only make the tool ask first or refuse a command.

Sources, read on 2026-12-19. The pages show no date.

- Rules: <https://antigravity.google/docs/rules>
- Custom subagents: <https://antigravity.google/docs/subagents>
- Permissions: <https://antigravity.google/docs/cli/permissions>

## What the repository gives the tool

- `AGENTS.md` is an always-on rules file. The tool loads it from the
  workspace folder and its parents up to the repository root, and it does
  not scan subfolders. There is no `GEMINI.md`.
- The tool cuts a rules file at 24,000 bytes, after the includes are
  expanded, with no warning. The parity test fails when `AGENTS.md` has more
  than 24,000 bytes.
- The four roles are in `.agents/agents/<role>.md`, with the same
  description and the same instructions as `.claude/agents/` and
  `.opencode/agents/`.

| Claude Code tool       | Antigravity CLI tool |
| ---------------------- | -------------------- |
| `Read`, `Grep`, `Glob` | `read_file`          |
| `Edit`                 | `edit_file`          |
| `Write`                | `write_file`         |
| `Bash`                 | `run_command`        |

The subagents page lists only these four names (and `send_message`). It has
no separate search tool, so `Grep` and `Glob` map to `read_file`. A name that
the tool does not know may make the subagent hang, so do not add one.

Not tested: this was written from the documentation, outside Antigravity.
Nobody checked here which instruction files a session receives.

## Permissions: no project file

The permissions page documents the rules only in the global
`~/.gemini/antigravity-cli/settings.json`, and no file inside a project and
no permission hook. So the repository commits no settings file for them: a
file that the tool never reads would give a false sense of safety. The
rules are the block below, and the parity test compares it with the rules of
the other two tools.

The page says that conflicts are evaluated as deny, then ask, then allow.
An entry is `action(target)`. `command(regex:...)` anchors the pattern as
`^(?:pattern)$`. `write_file` takes a path, not a glob, so each protected
path is a path below `<repo>`, and a path of R-023 that is protected at any
depth is covered at the repository root only. The regex flavor is not
documented: the patterns use only classes that POSIX and RE2 share, and they
are untested in the tool itself.

```json
{
  "permissions": {
    "deny": [
      "command(regex:git[[:space:]]+commit[[:space:]].*--no-verify.*)",
      "command(regex:git[[:space:]]+commit[[:space:]]+-n([[:space:]].*)?)",
      "command(regex:git[[:space:]]+commit.*[[:space:]]-n([[:space:]].*)?)",
      "command(regex:git[[:space:]]+push[[:space:]].*--no-verify.*)",
      "command(regex:git[[:space:]]+config[[:space:]].*core[.]hooksPath.*)",
      "command(regex:git[[:space:]]+config[[:space:]].*core[.]hookspath.*)",
      "command(regex:git[[:space:]]+-c[[:space:]]+core[.]hooksPath=.*)",
      "command(regex:git[[:space:]]+-c[[:space:]]+core[.]hookspath=.*)",
      "command(regex:chmod[[:space:]].*hooks.*)",
      "command(regex:rm[[:space:]].*hooks.*)",
      "command(regex:mv[[:space:]].*hooks.*)",
      "command(regex:gh[[:space:]]+issue[[:space:]]+comment[[:space:]].*)",
      "command(regex:gh[[:space:]]+pr[[:space:]]+comment[[:space:]].*)",
      "command(regex:gh[[:space:]]+pr[[:space:]]+review[[:space:]].*)",
      "command(regex:gh[[:space:]]+api[[:space:]].*/comments.*)",
      "command(regex:gh[[:space:]]+api[[:space:]].*/reviews.*)",
      "command(regex:python[[:space:]].*)",
      "command(regex:python3[[:space:]].*)",
      "command(regex:perl[[:space:]]+-e[[:space:]].*)",
      "command(regex:perl[[:space:]]+-i.*)",
      "command(regex:perl[[:space:]]+-pi.*)",
      "command(regex:ruby[[:space:]]+-e[[:space:]].*)",
      "command(regex:node[[:space:]]+-e[[:space:]].*)",
      "command(regex:sed[[:space:]]+-i.*)",
      "command(regex:sed[[:space:]].*[[:space:]]-i.*)",
      "command(regex:sed[[:space:]]+--in-place.*)",
      "command(regex:tee[[:space:]].*)"
    ],
    "ask": [
      "write_file(<repo>/AGENTS.md)",
      "write_file(<repo>/CLAUDE.md)",
      "write_file(<repo>/specs/*/spec.md)",
      "write_file(<repo>/.claude)",
      "write_file(<repo>/.opencode)",
      "write_file(<repo>/.agents)",
      "write_file(<repo>/.devsecops)",
      "write_file(<repo>/hooks)",
      "write_file(<repo>/config)",
      "write_file(<repo>/.github)",
      "write_file(<repo>/allowed_signers)",
      "write_file(<repo>/CONTRIBUTING.md)",
      "write_file(<repo>/SECURITY.md)",
      "write_file(<repo>/LICENSE)",
      "write_file(<repo>/.golangci.yml)",
      "write_file(<repo>/specs/003-job-model/contracts/catalogs.yaml)",
      "write_file(<repo>/specs/003-job-model/contracts/language-policy.yaml)"
    ]
  }
}
```

## Steps

1. Replace every `<repo>` with the absolute path of your clone.
2. Open `~/.gemini/antigravity-cli/settings.json`. If it has a `permissions`
   object, merge the `deny` and `ask` lists into it and keep your own
   entries. If it has none, add the object above.
3. Restart the CLI.
4. Run a denied command, for example `git commit --no-verify`, and check
   that the tool refuses it. Then ask it to edit `AGENTS.md` and check that
   it asks first.

The parity test checks the block, so a change to the deny rules of Claude
Code or OpenCode needs the same change here. After such a change, paste the
block again.
