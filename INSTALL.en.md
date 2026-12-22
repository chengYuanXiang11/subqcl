# TOK Assistant 0.7.0 · development site

Keep the original request across setup and login. Installing the assistant does not change model configuration or make paid calls. For a how-to question, answer without taking action.

## 1. Reuse or install

Verify https://subaihubda.koudingvip.com and the intended account. Reuse an existing connection. For an existing remote OAuth grant use section 3. Otherwise prefer the local CLI and tok-local when the host supports commands.

On an explicit install request, check subqcl --help for the version and site. If missing or different from 0.7.0, run `npm install -g subqcl@0.7.0-beta.0 --include=optional --ignore-scripts --registry=https://registry.npmjs.org/`. Without Node use the native package in /downloads/subqcl/manifest.json and verify SHA-256. Run `subqcl install --client <client>` for workbuddy, codex, claude, opencode, gemini or cursor. This installs Skill resources and local MCP. For host_managed_mcp run `subqcl skills install --client codex` and use the host tool for MCP registration. Check gateway_status.version from tok-local in this session. If absent or not 0.7.0, use the verified CLI only.

## 2. Local approval

Check subqcl status. Reuse authorized or authorization_pending. Run subqcl login --start only for not_authorized when the user wants to connect.

First send [Open TOK approval](verification_uri_complete) in chat, using the actual returned link. Include verification_uri (https://subaihubda.koudingvip.com/devices), user_code and expires_at. If the link does not open, have the user enter the pairing code on the fallback page, review the device and permissions, and click Confirm access. Never request secrets or a callback URL.

Run subqcl login --resume only after showing the message. If chat cannot display it immediately, end this turn and resume the same pending request when the user returns. For device_busy return to the existing process. Stop on denied or expired requests. Only pair again when asked. Local CLI can finish authorized queries if the session has not yet loaded MCP tools.

## 3. Remote only

Use the host's native OAuth flow with https://subaihubda.koudingvip.com/mcp (Streamable HTTP). Verify connection_status. If tools are missing in the session, preserve the task and ask to resume in a fresh session without logging in again.

## 4. Finish the original task

For an available balance use wallet or the authorized fields of balance. For costs by model today use report with group_by=model and actual_cost in USD. Use usage for totals only. Report missing permissions and failures separately. An install-only request needs no account queries. Use the [Skill](/skills/subqcl/SKILL.md) for later tasks.
