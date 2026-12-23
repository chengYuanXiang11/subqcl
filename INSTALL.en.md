# TOK assistant 0.10.0

Preserve the original task. Setup alone must not change models, modify keys or trigger paid inference.

## 1. Check and install

Default site: https://tok.my. If the request specifies an environment, apply its flags before every subqcl subcommand below, and use the matching site and server name. Stop on mismatch. Reuse the same site and account. For existing remote OAuth go to section 3.

Check subqcl --help for site and version. On requested installation, if missing or older, run `npm install -g subqcl@0.10.0-beta.0 --include=optional --ignore-scripts --registry=https://registry.npmjs.org/`. Without Node use the matching native package in /downloads/subqcl/manifest.json on the selected site and verify SHA-256. Do not downgrade.

Check subqcl install --help and run subqcl install --client <client> for the host. Distinguish codex from codex-desktop and claude from claude-desktop. See [other hosts](/skills/subqcl/clients/hosts.md). For host_managed_mcp use subqcl skills install --client codex and the host's own MCP manager. Check gateway_status.version and site on tok-local or the server named by --help. Continue via verified CLI if tools have not loaded. Report that limitation.

## 2. Local approval

Run subqcl status. Reuse authorized or authorization_pending. Only on a connection request with not_authorized run subqcl login --start.

Immediately show [Open TOK approval](verification_uri_complete), manual verification_uri, user_code and local deadline expires_at from the response. Let the user open and approve it. Never request secrets or callbacks.

After live delivery run subqcl login --resume once. If messages are buffered, end the turn and check the original request on return. For device_busy use the existing process. Stop on expiry or denial. For a requested overview use subqcl account overview once after approval.

## 3. Remote approval

Use the selected site's /mcp via Streamable HTTP and host OAuth. Verify connection_status. If tools are missing, suggest reconnecting or starting a fresh chat in the same client without another login.

## 4. Finish

Follow the [report format](/skills/subqcl/references/presentation.md). Use account_overview once for account, grants in plain language, balance and daily model usage. Omit raw fields. Use wallet or permitted balance fields, report with group_by=model for today's actual_cost in USD, and usage for totals only. Explain missing permissions. Follow the [Skill](/skills/subqcl/SKILL.md) for explicit model changes.


Only show meta.update notices when notify is true. Never upgrade without consent.

## Reference

Use `subqcl models offers --all` for prices and discounts. Filter by --key-id or --search. Pass --search glm-5.3 or a single JSON object. See [CLI](/docs/cli.json), [MCP](/docs/mcp.json) and [assistant API](/docs/openapi.json). For Skill-only installation keep the subqcl folder and all references from tok-agent.zip. Account access requires separate authorization.
