---
name: cp3r
description: Run the Perseus Kluster update workflow only when explicitly asked for /cp3r or $cp3r. Check, commit, push, rebuild, reinstall and verify the local pk CLI.
---

Work from the Perseus repository root. Stop on any failed check, push, build or verification. Leave uc, cluster state and other worktrees alone.

1. Review the current branch, staged and unstaged diffs, and untracked files. Confirm origin points to saasak/perseus on GitHub. Refuse detached HEAD and archive branches. The repository is public. Exclude secrets, private notes, personal commit emails and unrelated changes. Run `make check` and relevant tests for any other changed components.
2. Commit intended changes in coherent conventional commits, skipping if clean. Check outgoing commits for unintended public content. Push only the current branch with `git push -u origin "HEAD:refs/heads/$branch"`, where branch comes from `git branch --show-current`. Never force push or push tags. Verify the exact remote branch tip with `git ls-remote` against `git rev-parse HEAD`.
3. Ensure the build inputs match the pushed commit. Run `make build` to rebuild and atomically install into `~/.local/bin/pk`. A CLI needs no restart. Do not stop running processes.
4. Verify `cmp cli/bin/pk ~/.local/bin/pk`, `command -v pk` and `pk perseus help`. Check the installed revision with `env -u GOROOT go version -m ~/.local/bin/pk` against HEAD. Report any PATH shadowing or dirty build. Avoid doctor and passthrough during verification because they can install uc.
5. Report branch, commit, push, checks and installation result. Do not create a release or deploy anything.
