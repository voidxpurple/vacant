# Security policy

## Reporting a vulnerability

Please do not open a public issue for a security problem.

Use the private report form of this repository: open the **Security** tab and
choose **Report a vulnerability**. Include what you found, how to reproduce
it and what it could allow.

Examples of what to report:

- a way to read or leak the Discord token or other secrets;
- a command that a member can run without the maintainer role;
- input from a job source that can break out of its field, for example into
  a message mention or a command.

## What happens next

A maintainer reads the report, confirms or rejects it and keeps you informed.
Fixes go through the normal pull request flow, with a signed maintainer
commit when protected files are involved.

## Supported versions

Only the latest release and the `main` branch receive fixes.

## Secrets

If you find a real secret in the repository or its history, report it
privately as above. Never test with someone else's credentials.
