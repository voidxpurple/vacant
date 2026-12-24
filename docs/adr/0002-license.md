# ADR-002: License and contribution terms

Status: accepted
Date: 2026-12-01

Note, 2026-12-24: the amendment at the end of this ADR opens contributions
to people outside the Void community. It replaces the limit stated in the
context and in the decision. The license and the inbound terms do not change.

## Question

Which license should Vacant use, and how are inbound contributions
licensed, when the commit rule forbids trailers and therefore a DCO
sign-off?

## Context

Vacant is a public Discord bot and a reference for a governed Go
repository. The repository already carries an MIT `LICENSE`, but no ADR
records the choice, and `CONTRIBUTING.md` only points at the file. The
project takes contributions from maintainers and, for now, only from
members of the Void community, so the license must be clear to people
who use the code, to people who copy the reference, and to people who
send a patch.

`ER-006` and `R-022` allow a summary line only: no body and no trailers.
The Developer Certificate of Origin (DCO) is accepted through a
sign-off, a trailer, so a DCO sign-off is not available (S4). A
contributor license agreement (CLA) would add a separate signature and
bookkeeping step. The decision therefore needs terms that work without
either mechanism, or a short statement in `CONTRIBUTING.md` that has the
same effect.

The three candidate licenses are open source and all disclaim warranty
and liability. They differ in patent terms, trademark terms,
contribution terms and copyleft (S1, S2, S3, S5).

## Options

### (a) MIT

MIT grants permission to use, copy, modify, merge, publish, distribute,
sublicense and sell the software, on the condition that the copyright
and permission notice stay in copies or substantial portions (S1). It
is short and familiar, and it lets others reuse the reference in
closed and open projects without source disclosure. The license text
has no express patent grant, no trademark clause and no contribution
clause (S1). Inbound terms would rest on a statement in
`CONTRIBUTING.md` and on the GitHub Terms of Service, which licenses
content added to a repository under the same terms as the repository
license ("inbound=outbound") (S6).

### (b) Apache-2.0

Apache-2.0 is permissive like MIT, with three differences that matter
here. It grants an express patent license from each contributor, and
that grant ends for a party that sues over the work (S2, section 3). It
does not grant trademark rights beyond describing the origin of the
work (S2, section 6). It licenses any contribution intentionally
submitted for inclusion under the same terms, unless the contributor
states otherwise (S2, section 5). That last clause gives inbound terms
without a CLA or a trailer. The price is a longer text, a duty to keep
notices and to mark changed files, and a `NOTICE` file only if the work
has one (S2, section 4; S7). Licensed works and larger works may still
be distributed under other terms and without source (S5).

### (c) AGPL-3.0

AGPL-3.0 is a strong copyleft license. A modified version must be
licensed as a whole under the same terms when it is conveyed, and
section 13 adds a network clause: if a modified version is offered to
users over a network, those users must be offered its Corresponding
Source (S3, sections 5 and 13; S5). For a bot that runs as a service,
that keeps modifications open. It also means that an operator who
changes the bot and hosts it takes on source-offer duties, and that
code copied from the reference into another project brings the same
terms with it. That obligation is a cost for a community project that
wants patches and reuse.

### Comparison

| Criterion        | MIT        | Apache-2.0         | AGPL-3.0         |
| ---------------- | ---------- | ------------------ | ---------------- |
| Patent grant     | None (S1)  | Yes (S2, s. 3)     | Yes (S3, s. 11)  |
| Trademark        | None (S1)  | Not granted (S2)   | Not granted (S3) |
| Inbound terms    | Prose (S6) | License (S2, s. 5) | No clause (S3)   |
| Network copyleft | No         | No                 | Yes (S3, s. 13)  |
| Reuse in closed  | Yes        | Yes                | No               |
| Text length      | Short      | Long               | Long             |

## Decision

Adopt Apache-2.0, identified as `Apache-2.0` by SPDX (S7), and license
inbound contributions under the same terms. Apache-2.0 section 5 covers
a contribution that is intentionally submitted for inclusion, so the
project needs no CLA and no DCO sign-off trailer (S2, S4). This is the
same inbound=outbound rule that GitHub applies to a repository with a
license notice, but the license states it for every channel, not only
for a pull request on GitHub (S6).

`CONTRIBUTING.md` states the rule in plain words: by submitting a
change for inclusion, a contributor licenses it under Apache-2.0 and
confirms that they wrote it or have the right to submit it under those
terms (the certification the DCO asks for, without its trailer) (S4).
A contributor who cannot accept those terms should not submit the
change. No separate CLA is introduced.

For now, contributions come only from members of the Void community.
Maintainers close pull requests from others with a short note. This is
a process limit, not a license term.

Contributors keep their copyright in their changes and license those
changes under Apache-2.0; the project uses no CLA and takes no copyright
assignment. The repository writes a single copyright notice for 2026
naming "Vacant contributors" as the holder, in the footer of
`README.md`, while `LICENSE` holds the official Apache-2.0 text with
its appendix placeholders unchanged.

The current MIT text is replaced in a maintainer-signed commit, as
`LICENSE` is a protected file (R-023, ER-007).

For community conduct, adopt the Contributor Covenant version 2.1,
which defines standards, scope and an enforcement ladder (S8). Reports
go to a private ticket or thread on the Void Discord server that only
the maintainers can see; the repository holds no invite link. A report
about a maintainer is handled without that maintainer. This is a known
limit: a person outside the Discord server has no private way to report
a conduct problem, so the maintainers will revisit it; a project email
address is the option left open.

## Consequences

Easier: the license grants patent rights, reserves the project name,
and states the inbound terms in the license itself. A contributor needs
no CLA, no signature and no trailer. A reader of the reference knows
what they may copy.

Harder: the license text is longer; distributors must keep notices,
mark changed files and pass on a `NOTICE` file if one exists (S2,
section 4). Replacing the current MIT text needs a maintainer decision
and a signed commit; the maintainer checks that the change is allowed
before accepting this ADR.

Watch: a dependency whose license cannot be combined with Apache-2.0;
copied snippets that arrive without a notice; the `CONTRIBUTING.md`
wording drifting from the license; the Discord-only conduct route, which
the maintainers must revisit; and a maintainer accepting this ADR
without updating `LICENSE`, `CONTRIBUTING.md` and
`CODE_OF_CONDUCT.md` in the same signed change set.

## Sources

All sources accessed 2026-12-01.

- S1: Open Source Initiative, "The MIT License":
  <https://opensource.org/license/mit>.
- S2: Apache Software Foundation, "Apache License, Version 2.0":
  <https://www.apache.org/licenses/LICENSE-2.0>.
- S3: Free Software Foundation, "GNU Affero General Public License":
  <https://www.gnu.org/licenses/agpl-3.0.html>.
- S4: Developer Certificate of Origin, version 1.1:
  <https://developercertificate.org/>.
- S5: Choose a License, "Licenses":
  <https://choosealicense.com/licenses/>.
- S6: GitHub Terms of Service, "Contributions Under Repository
  License":
  <https://docs.github.com/en/site-policy/github-terms/github-terms-of-service>.
- S7: SPDX, "Apache License 2.0":
  <https://spdx.org/licenses/Apache-2.0.html>.
- S8: Contributor Covenant, version 2.1:
  <https://www.contributor-covenant.org/version/2/1/code_of_conduct/>.

## Amendment 2026-12-24: external contributors

Amendment status: accepted

This amendment answers issue #533. The decision above took contributions
only from members of the Void community, "for now", as a process limit and
not a license term. The maintainers decided to end that limit.

### Amendment decisions

- Anyone may contribute. Membership of the Void community is not a
  condition, and maintainers no longer close a pull request because its
  author is not a member.
- An external contributor takes only an issue labeled `good first issue` or
  `help wanted`, and only one that needs no protected file (R-023).
- The inbound terms stay the same for everyone: a contribution is licensed
  under Apache-2.0, with no CLA and no sign-off trailer.

### Amendment consequences

- Easier: a person who finds the repository can send a patch without
  joining a Discord server first.
- Harder: maintainers must keep enough issues with the two labels, and
  must not put them on an issue that touches a protected file.
- Watch: the conduct route is still a private ticket or thread on the Void
  Discord server, so an external contributor who is not on that server has
  no private way to report a conduct problem. This amendment does not
  settle that limit; it makes the review promised above more pressing.
