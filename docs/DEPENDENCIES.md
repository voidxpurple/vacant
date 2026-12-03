# Dependencies

Every module in `apps/bot/go.mod` has an entry here (ER-003, R-030).
The `dependencies` step fails when a module has no entry, when a field is
empty, or when an entry names a module that is no longer in `go.mod`.

Each entry is a `## <module path>` heading followed by three bullets:

- **What it solves:** the problem the module addresses.
- **Why not the standard library:** why the standard library is not enough.
- **Maintenance cost:** the upkeep the module adds.

There are no modules yet.
