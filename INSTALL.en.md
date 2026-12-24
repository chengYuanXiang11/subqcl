# TOK assistant 0.11.1

Setup alone must not change models or keys or run paid requests.

## 1. Check and install

Default to https://tok.my. Keep any explicit environment flags before all subcommands. Stop on site mismatch. Reuse existing remote OAuth per section 3.

Run subqcl --help initially or on account/site/client changes. If requested and missing or old, run `npm install -g subqcl@0.11.1 --include=optional --ignore-scripts --registry=https://registry.npmjs.org/`. Without Node use /downloads/subqcl/manifest.json and verify SHA-256. Do not downgrade.

Connect with subqcl setup --client <client>. Install only with subqcl install --client <client>. Distinguish codex from codex-desktop and claude from claude-desktop. Use subqcl install --help only for unknown hosts. For host_managed_mcp use subqcl skills install --client codex and the host's own MCP manager. Check gateway_status.version and site on tok-local or the server named by --help. Continue via verified CLI if tools have not loaded. Report that limitation.

## 2. Local approval

Use connection from setup or run subqcl status. Reuse authorized or authorization_pending. Only on a connection request with not_authorized run subqcl login --start.

Immediately show [Open TOK approval](verification_uri_complete), manual verification_uri, user_code and local deadline expires_at from the response. Let the user open and approve it. Never request secrets or callbacks.

End the turn immediately after sharing the link. Never poll in chat. After approval the next read, e.g. subqcl account overview, resumes the grant. Use subqcl login --resume only for a single check. Reuse pending requests. Stop on denial or expiry. Beware device_busy.

## 3. Remote approval

Use host OAuth on this site's /mcp (Streamable HTTP). Check connection_status. If missing, reconnect or start a fresh chat in this client without a new login.

## 4. Finish

Stop for install-only. Otherwise use account_overview once for grants, balance and daily model usage. For other queries use wallet or allowed balance fields, report with group_by=model for actual_cost in USD. Explain gaps. Verify project integration in server code and preserve existing services.


Only show meta.update notices when notify is true. Never upgrade without consent.

## Reference

Use the installed Skill. Check command help or the tool schema if unsure. Only if still unclear or asked, read the relevant public docs on the verified site without credentials (see /skills/subqcl/references/account.md). Use subqcl models offers --all for prices and keys. Compare with subqcl models compare --input-tokens N --output-tokens M --runs R. For requested exports, use subqcl billing export with filters and --wait last. Resume only by export_id. For Skill only keep the whole subqcl folder from tok-agent.zip.

Use sanitized diagnostics. Never read secrets. Preview with subqcl models probe and wait for explicit approval of scope and cost.
