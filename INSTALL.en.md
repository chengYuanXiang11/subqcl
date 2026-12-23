# TOK assistant 0.11.0

Setup alone must not change models or keys or run paid requests.

## 1. Check and install

Default to https://tok.my. Keep any explicit environment flags before all subcommands. Stop on site mismatch. Reuse existing remote OAuth per section 3.

Check subqcl --help once or after account, site or client changes. Install only if requested and missing or older with `npm install -g subqcl@0.11.0 --include=optional --ignore-scripts --registry=https://registry.npmjs.org/`. Without Node use the matching /downloads/subqcl/manifest.json package and verify SHA-256. Do not downgrade.

Use subqcl setup --client <client> to connect. For installation only use subqcl install --client <client>. Distinguish codex from codex-desktop and claude from claude-desktop. Use subqcl install --help only for unknown hosts. For host_managed_mcp use subqcl skills install --client codex and the host's own MCP manager. Check gateway_status.version and site on tok-local or the server named by --help. Continue via verified CLI if tools have not loaded. Report that limitation.

## 2. Local approval

Use connection from setup or run subqcl status. Reuse authorized or authorization_pending. Only on a connection request with not_authorized run subqcl login --start.

Immediately show [Open TOK approval](verification_uri_complete), manual verification_uri, user_code and local deadline expires_at from the response. Let the user open and approve it. Never request secrets or callbacks.

End the turn immediately after sharing the link. Never poll in chat. After approval the next read, e.g. subqcl account overview, resumes the grant. Use subqcl login --resume only for a single check. Reuse pending requests. Stop on denial or expiry. Beware device_busy.

## 3. Remote approval

Use the selected site's /mcp via Streamable HTTP and host OAuth. Verify connection_status. If tools are missing, suggest reconnecting or starting a fresh chat in the same client without another login.

## 4. Finish

Stop for install-only. Otherwise use account_overview once for grants, balance and daily model usage. For separate requests use wallet or allowed balance fields, report with group_by=model for actual_cost in USD. Explain gaps. Verify project integration in server code and preserve existing services.


Only show meta.update notices when notify is true. Never upgrade without consent.

## Reference

Use the installed Skill. Skip routine plans, help and web lookups. Use subqcl models offers --all for prices, discounts and key mapping. Use subqcl models compare --input-tokens N --output-tokens M --runs R for totals and differences. For requested exports, use subqcl billing export with filters and --wait last. Resume only by export_id. For Skill only keep the whole subqcl folder from tok-agent.zip.

Use sanitized diagnostics only. Never read credential files. Preview with subqcl models probe and wait for explicit approval of scope and cost.
