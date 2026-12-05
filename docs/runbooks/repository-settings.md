# Repository settings

Runbook for the settings of `voidxpurple/vacant` that protect `main`
(R-033 in `specs/001-governance/spec.md`). Only an organization admin can
change them. Every check below uses the GitHub CLI (`gh`) and needs read
access to the repository settings.

## Settings

Apply them as one repository ruleset named `protect-main`, enforcement
`active`, targeting the branch `main` (`~DEFAULT_BRANCH`), with no bypass
actors.

- Restrict deletions: on. `main` cannot be deleted.
- Block force pushes: on. History is never rewritten.
- Require a pull request: on. No direct push to `main`.
- Required approvals: 0 while one maintainer is active, because the second
  maintainer has not started and a required approval would block all work.
  It becomes 1 when the second maintainer starts (see "When the second
  maintainer starts").
- Require review from code owners: off while one maintainer is active, and
  on with the approval. `CODEOWNERS` covers the protected paths (R-023).
- Dismiss stale approvals on new commits: on. A review matches the code
  that merges.
- Require review conversations to be resolved: on.
- Allowed merge methods: `merge` only. Squash and rebase are never allowed.
- Require status checks: `pipeline (ci mode)` and `commit messages`. They
  are the jobs of the `ci` workflow (R-021).
- Require branches to be up to date: on. CI tests the head of the pull
  request, not the result of the merge. A branch that is behind `main`
  must be updated before it merges.
- Do not enforce the checks on create: off.
- Require linear history: off. The project merges with merge commits.

The required status checks are the two jobs of
`.github/workflows/ci.yml`. If a job is renamed, change the ruleset in the
same pull request.

The ruleset has no signed-commits rule. The guard of the `pipeline (ci mode)`
check enforces signatures for protected paths (R-023), not the ruleset. This
holds while the reviews are off.

Do not add a bypass actor, not even for an admin. A change that needs a
bypass goes through a pull request like any other.

## Apply

Set the repository, then create the ruleset from the file next to this
runbook:

```bash
repo=voidxpurple/vacant
gh api -X POST "repos/$repo/rulesets" \
  --input docs/runbooks/protect-main.ruleset.json
```

Alternative, in the web UI:

1. Open Settings, Rules, Rulesets, New branch ruleset.
2. Name it `protect-main`, set enforcement to Active and target the
   default branch.
3. Turn on each setting of the list above.
4. Save.

Then run the checks of the next section.

## Verify

Set the repository again if the shell is new:

```bash
repo=voidxpurple/vacant
```

The ruleset exists, is active and has no bypass actor:

```bash
gh api "repos/$repo/rulesets" \
  --jq '.[] | {id, name, enforcement}'
id=$(gh api "repos/$repo/rulesets" \
  --jq '.[] | select(.name == "protect-main") | .id')
gh api "repos/$repo/rulesets/$id" --jq '.bypass_actors'
```

The expected enforcement is `active` and the expected bypass list is `[]`.

Each rule is present with the expected parameters:

```bash
gh api "repos/$repo/rulesets/$id" --jq '.rules[] | .type'
gh api "repos/$repo/rulesets/$id" \
  --jq '.rules[] | select(.type == "pull_request") | .parameters'
gh api "repos/$repo/rulesets/$id" \
  --jq '.rules[] | select(.type == "required_status_checks") | .parameters'
```

The expected rule types are `deletion`, `non_fast_forward`,
`pull_request` and `required_status_checks`.
The pull request parameters show `required_approving_review_count` as `0`,
`require_code_owner_review` as `false`,
`required_review_thread_resolution` as `true` and `allowed_merge_methods`
as `["merge"]`. The status checks parameters show
`strict_required_status_checks_policy` as `true` and
`do_not_enforce_on_create` as `false`, and list `pipeline (ci mode)` and
`commit messages`.

The rules that apply to `main`, whatever their source:

```bash
gh api "repos/$repo/rules/branches/main" --jq '.[].type'
```

`CODEOWNERS` is valid, so the code-owner review can be required when the
second maintainer starts:

```bash
gh api "repos/$repo/codeowners/errors" --jq '.errors'
```

The expected result is `[]`.

## Behavior checks

Warning: run the Verify section first and stop if any rule type is missing.
The push checks below change `main` when the ruleset is not active.

Run the checks on a throwaway branch and delete it afterwards. Never use
`--no-verify`: the checks below must fail on the server, not on the hook.
Checks 1 and 4 push from a local branch, so the pre-push hook runs first
and takes about a minute.

1. Direct push. Commit on a throwaway branch, then push it to `main`:

   ```bash
   git push origin HEAD:main
   ```

   GitHub must reject it with a message that `main` is protected and
   changes must go through a pull request.

2. Commit not signed by a maintainer. Create a throwaway branch and append
   the line `probe` to `config/commit-scopes.txt`, a protected file that is
   not Markdown, through the contents API. No local hook is bypassed, and
   the commit is not signed by a key in `allowed_signers`. The new content
   is built in a pipe, so no byte of the original is lost:

   ```bash
   branch=throwaway-unsigned-check
   path=config/commit-scopes.txt
   sha=$(gh api "repos/$repo/git/ref/heads/main" --jq .object.sha)
   gh api -X POST "repos/$repo/git/refs" \
     -f ref="refs/heads/$branch" -f sha="$sha"
   file_sha=$(gh api "repos/$repo/contents/$path?ref=$branch" --jq .sha)
   { gh api "repos/$repo/contents/$path?ref=$branch" --jq .content \
       | tr -d '\n' | base64 -d; printf 'probe\n'; } | base64 -w0 \
     > /tmp/probe.b64
   gh api -X PUT "repos/$repo/contents/$path" \
     -f message="chore(config): check the guard" -f branch="$branch" \
     -f sha="$file_sha" -f content="$(cat /tmp/probe.b64)"
   gh pr create --repo "$repo" --base main --head "$branch" \
     --title "chore(config): check the guard" --body "Throwaway check."
   ```

   Wait for the checks to start, then watch them:

   ```bash
   sleep 30
   gh pr checks "$branch" --repo "$repo" --watch
   ```

   The command exits with a non-zero status when a check fails. That is
   expected here: `pipeline (ci mode)` must fail.

   Confirm that the guard is what failed. Get the run id, then show the
   failed log:

   ```bash
   id=$(gh run list --branch "$branch" --repo "$repo" --limit 1 \
     --json databaseId --jq '.[0].databaseId')
   gh run view "$id" --repo "$repo" --log-failed
   ```

   The summary must list `guard` as FAIL. The merge must stay blocked:

   ```bash
   gh pr view "$branch" --repo "$repo" --json mergeStateStatus
   ```

3. Protected path. The pull request of check 2 touches a protected path.
   While approvals are off, no review is required, so this check does not
   apply: the guard of check 2 is what blocks the merge. After the second
   maintainer starts, run:

   ```bash
   gh pr view "$branch" --repo "$repo" --json reviewDecision,reviewRequests
   ```

   The review decision must be `REVIEW_REQUIRED` and the maintainers team
   must be requested. In both cases, close the pull request and delete the
   branch:

   ```bash
   gh pr close "$branch" --repo "$repo" --delete-branch
   rm -f /tmp/probe.b64
   ```

4. Force push and deletion. Both must be rejected:

   ```bash
   git push --force origin HEAD:main
   git push origin --delete main
   ```

## When the second maintainer starts

Turn the reviews on: one approval and code-owner review. Find the ruleset
id, change the two values in the JSON file and `PUT` it:

```bash
repo=voidxpurple/vacant
id=$(gh api "repos/$repo/rulesets" \
  --jq '.[] | select(.name == "protect-main") | .id')
jq '(.rules[] | select(.type == "pull_request") | .parameters)
    |= (.required_approving_review_count = 1
        | .require_code_owner_review = true)' \
  docs/runbooks/protect-main.ruleset.json > /tmp/protect-main.json
gh api -X PUT "repos/$repo/rulesets/$id" --input /tmp/protect-main.json
rm -f /tmp/protect-main.json
```

Then run the Verify section: the approvals must be `1` and the code-owner
review `true`. In the same pull request, set the same two values in
`docs/runbooks/protect-main.ruleset.json`, and update R-033 and this
runbook to say the reviews are on.

## Sources

Accessed 2026-12-04.

- About rulesets:
  <https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/managing-rulesets/about-rulesets>
- Available rules for rulesets:
  <https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/managing-rulesets/available-rules-for-rulesets>
- Rulesets REST API:
  <https://docs.github.com/en/rest/repos/rules>
