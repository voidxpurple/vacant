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
- Required approvals: 1. A person reviews every change.
- Require review from code owners: on. `CODEOWNERS` covers the protected
  paths (R-023).
- Dismiss stale approvals on new commits: on. A review matches the code
  that merges.
- Require status checks: `pipeline (ci mode)` and `commit messages`. They
  are the jobs of the `ci` workflow (R-021).
- Require branches to be up to date: off. A branch that is only behind
  `main` is fine.
- Require linear history: off. The project merges with merge commits.

The required status checks are the two jobs of
`.github/workflows/ci.yml`. If a job is renamed, change the ruleset in the
same pull request.

The ruleset has no signed-commits rule. The guard of the `pipeline (ci mode)`
check enforces signatures for protected paths (R-023), not the ruleset.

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
The pull request parameters show `require_code_owner_review` as `true` and
`required_approving_review_count` as `1`. The status checks list
`pipeline (ci mode)` and `commit messages`.

The rules that apply to `main`, whatever their source:

```bash
gh api "repos/$repo/rules/branches/main" --jq '.[].type'
```

`CODEOWNERS` is valid, so the code-owner review can be required:

```bash
gh api "repos/$repo/codeowners/errors" --jq '.errors'
```

The expected result is `[]`.

## Behavior checks

Warning: run the Verify section first and stop if any rule type is missing.
The push checks below change `main` when the ruleset is not active.

Run the checks on a throwaway branch and delete it afterwards. Never use
`--no-verify`: the checks below must fail on the server, not on the hook.

1. Direct push. Commit on a throwaway branch, then push it to `main`:

   ```bash
   git push origin HEAD:main
   ```

   GitHub must reject it with a message that `main` is protected and
   changes must go through a pull request.

2. Commit not signed by a maintainer. Create a throwaway branch and change
   a protected path through the contents API, so that no local hook is
   bypassed and the commit is not signed by a key in `allowed_signers`:

   ```bash
   branch=throwaway-unsigned-check
   sha=$(gh api "repos/$repo/git/ref/heads/main" --jq .object.sha)
   gh api -X POST "repos/$repo/git/refs" \
     -f ref="refs/heads/$branch" -f sha="$sha"
   file_sha=$(gh api "repos/$repo/contents/CONTRIBUTING.md?ref=$branch" \
     --jq .sha)
   content=$(gh api "repos/$repo/contents/CONTRIBUTING.md?ref=$branch" \
     --jq .content | tr -d '\n' | base64 -d; printf '\n')
   gh api -X PUT "repos/$repo/contents/CONTRIBUTING.md" \
     -f message="docs(docs): check the guard" -f branch="$branch" \
     -f sha="$file_sha" -f content="$(printf '%s' "$content" | base64 -w0)"
   gh pr create --repo "$repo" --base main --head "$branch" \
     --title "docs(docs): check the guard" --body "Throwaway check."
   gh pr checks "$branch" --repo "$repo"
   ```

   The `pipeline (ci mode)` check must fail at the guard and the merge must
   stay blocked:

   ```bash
   gh pr view "$branch" --repo "$repo" --json mergeStateStatus
   ```

3. Protected path. Open a pull request that changes a file of
   `CODEOWNERS`, for example `CONTRIBUTING.md`:

   ```bash
   gh pr view --json reviewDecision,reviewRequests
   ```

   The review decision must be `REVIEW_REQUIRED` and the maintainers team
   must be requested.

4. Force push and deletion. Both must be rejected:

   ```bash
   git push --force origin HEAD:main
   git push origin --delete main
   ```

Close the pull requests and delete the throwaway branch when the checks
are done.

## Sources

Accessed 2026-12-04.

- About rulesets:
  <https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/managing-rulesets/about-rulesets>
- Available rules for rulesets:
  <https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/managing-rulesets/available-rules-for-rulesets>
- Rulesets REST API:
  <https://docs.github.com/en/rest/repos/rules>
