# Perseus contributor instructions

Read `README.md` and `docs/PLAN.md` before implementing. The plan is the handover from the product discussion; distinguish agreed requirements from recommendations and unresolved choices.

- Be concise. When planning, finish with unanswered questions.
- Internal name Perseus; public name Perseus Kluster; CLI `pk`.
- Keep Perseus independent. Do not modify other application repositories as part of normal Perseus work.
- Use standard Git worktrees, with sibling checkouts under the parent directory. No worktree helper is needed.
- Preserve existing uncloud installations and user data. Never silently replace an incompatible `uc`.
- Use explicit process argument arrays; preserve passthrough input/output, signals and exit status. Avoid parsing presentation output where structured interfaces exist.
- Keep administrative credentials server-side. Bootstrap and recovery must work over SSH without a working IAM login.
- Pin supported dependency/image versions; verify current upstream documentation before committing to an API or CLI contract.
- Meaningful tests for bootstrap recovery, passthrough behavior, authorization and upgrades; avoid tests that merely mirror implementation.
- For Svelte development, first use the Svelte MCP `list-sections`, retrieve relevant documentation, and run `svelte-autofixer` until clear. Use current Svelte 5/SvelteKit practices. The IAM project lives under `apps/iam`.
- Only publish reviewed changes on explicit request. Do not infer consent for DNS mutations, real cluster deployment or a license choice.
