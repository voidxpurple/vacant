# Contracts of 004-publish-jobs

- `messages/`: the locale bundles `pt-BR.yaml` (default) and `en.yaml`, one
  flat map of message keys to text. Accented text lives only here (R-018).
  A parity test in `internal/architecture` fails when a key is in one bundle
  and not in the other, and a scan fails when an accented letter appears
  outside a `contracts/messages/` folder.
