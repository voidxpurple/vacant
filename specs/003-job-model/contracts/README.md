# Contracts of 003-job-model

- `catalogs.yaml` (protected) holds the catalogs of R-002. The parity test is
  `TestCatalogParity` in `internal/architecture`.
- `language-policy.yaml` (protected) holds the policy of R-005. The loader is
  `LoadLanguagePolicy` in `internal/adapters/config`; its tests
  load this file and compare it with the domain catalogs.
- `job.schema.json` is the structure of an accepted job (R-001). Its
  required fields and its enums are compared with the `Job` type and the
  catalogs by the tests in `internal/architecture`.
- `maxLength` in `job.schema.json` equals the matching `Max...Length`
  constant of `internal/domain`; a test in `internal/architecture` fails
  when one differs. A JSON Schema `maxLength` counts Unicode code points,
  and the `Job` counts UTF-16 code units. A character outside the basic
  plane (an emoji, for example) is one code point and two code units, so
  the schema accepts more of such text than the `Job` does. The schema is
  the looser check; the `Job` stays the stricter one and is the source of
  truth.
- `aliases.yaml` is created by an issue of this feature. Not created yet.
