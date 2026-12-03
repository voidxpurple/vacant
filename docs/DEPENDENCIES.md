# Dependencies

Every direct module in `apps/bot/go.mod` (a `require` without
`// indirect`) has an entry here (ER-003, R-030). The `dependencies` step
fails when a direct module has no entry, when a field is empty, or when an
entry names a module that is not a direct requirement.

Entries live under the `## Go modules` section. The step ignores every
other section and every fenced code block. Each entry is a
`### <module path>` heading followed by three bullets, with the text on the
same line as the label:

```markdown
### example.com/module

- **What it solves:** the problem the module addresses.
- **Why not the standard library:** why the standard library is not enough.
- **Maintenance cost:** the upkeep the module adds.
```

## Go modules

There are no direct modules yet.
