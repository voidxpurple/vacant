# Contracts of 003-job-model

- `catalogs.yaml` (protected) holds the catalogs of R-002. The parity test is
  `TestCatalogParity` in `apps/bot/internal/architecture`.
- `language-policy.yaml` (protected) holds the policy of R-005. The loader is
  `LoadLanguagePolicy` in `apps/bot/internal/adapters/config`; its tests
  load this file and compare it with the domain catalogs.
- `aliases.yaml` and `job.schema.json` are created by the issues of this
  feature. Not created yet.
