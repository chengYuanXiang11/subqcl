# TOK assistant 0.13.4

Use only https://tok.my and reuse the same account. Stop on a site mismatch. For existing remote OAuth or no terminal, use /mcp on this site. The user approves access. Check connection_status and suggest reconnecting in the same client if tools are missing.

## Local setup

Replace CLIENT with the current host ID, such as workbuddy, codex or codex-desktop. Run once.

```sh
npx -y --ignore-scripts subqcl@0.13.4 setup --client CLIENT
```

Load the Skill after installation. The installer repairs missing official references and preserves custom files and other services. For installation alone replace setup with install and stop. No global installation is needed. Use Node.js 22.13 or newer with npm, or connect to the site's remote MCP.

In examples, subqcl means the returned executable or a verified local binary. Use cli_argv as the command prefix, passing arguments separately and site flags only once. Check site and version with subqcl --help. For an installed copy use subqcl setup --client CLIENT or subqcl install --client CLIENT for repair. Verify the npm tarball against SHA-256 in /downloads/subqcl/manifest.json.

## Follow the result

- Follow next_action and hint. For show_authorization use verification_uri_complete, verification_uri, user_code and expires_at from connection for the link, backup URL, pairing code and deadline. End the turn and let the user approve.
- After approval use account_overview once. If local tok-local is unavailable, run fallback_argv for subqcl account overview to resume the pairing. Verify gateway_status.version and site when the host loads the tools.
- If connection is absent check subqcl status. Use subqcl login --start only if requested and unauthorized. Use subqcl login --resume for a single status check. Avoid duplicate requests on device_busy.
- For host_managed_mcp register through the host. Codex can use subqcl skills install --client codex separately. Run install again with the same version for missing references. Preserve custom files.

## Queries

Read wallet or permitted balance fields and actual_cost for daily usage with group_by=model. Use subqcl models offers --all for quotes, subqcl models compare for estimates and subqcl billing export for requested exports. See the [product manual](/docs/tok), [Skill](/skills/subqcl/SKILL.md) and [account reference](/skills/subqcl/references/account.md). Only write or spend on request. Confirm scope and cost before batch tests.

Keep commands, tool names and internal IDs out of user-facing replies. Reuse the same site and account via MCP or cli_argv.

Use doctor --json for diagnostics. Do not open credential files, .npmrc or past sessions.

Use node ~/.config/subqcl-js/prod/bin/subqcl.cjs doctor --json for diagnostics. Use site list before an ambiguous request. Ask if no site is selected. Only use site_env on local MCP for an explicit prod, pre or dev selection. Never search folders or switch sites on error.
