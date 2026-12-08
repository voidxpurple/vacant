# Contracts of 003-job-model

- `catalogs.yaml` (protected) holds the catalogs of R-002. The parity test is
  `TestCatalogParity` in `internal/architecture`.
- `language-policy.yaml` (protected) holds the policy of R-005. The loader is
  `LoadLanguagePolicy` in `internal/adapters/config`; its tests
  load this file and compare it with the domain catalogs.
- `job.schema.json` is the structure of an accepted job (R-001). Its
  required fields and its enums are compared with the `Job` type and the
  catalogs by the tests in `internal/architecture`.
- `aliases.yaml` is created by an issue of this feature. Not created yet.
