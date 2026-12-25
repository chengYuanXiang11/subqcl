# AGENTS.md — subqcl

`subqcl` is the public TypeScript CLI, local stdio MCP server, and user-facing Skill for TOK. Keep this repository public-safe: never commit internal hostnames, private tokens, real user emails, or internal operational runbooks here.

## Repository Layout

- `npm/src/` — CLI and local MCP source (bundled into `npm/bin/cli.cjs` via esbuild; zero runtime npm dependencies).
- `skill/` — End-user Skill (`SKILL.md` and `references/*.md`) bundled into both the npm package and `release/subqcl-site.zip`. Do not put developer or release instructions here.
- `npm/test/` — Unit, loopback HTTP, install/upgrade, and scenario tests (`node verify.mjs`).
- `npm/release.py` & `npm/test_release.py` — Release preflight, site bundle builder (`release/subqcl-site.zip`), and Skill/package anti-regression tests.
- `INSTALL.md`, `INSTALL.en.md`, `README.md`, `npm/README.md` — Must all reference the exact `subqcl@X.Y.Z` matching `npm/package.json`.

## Client & Security Invariants

1. **Static slot routing**: Personal commands always use the `personal` slot; `admin_*` commands always use the `admin` slot. Never silently fall back across accounts or roles.
2. **Explicit revocation only**: `revoke` and `accounts revoke` must always require `--account-id` or `--slot personal|admin|pending`. Never revoke a default account when called without arguments; shared grants (`personal === admin`) must require `--account-id`.
3. **Credential isolation**: Store tokens only in `<root>/private/credentials.json` (`0600`). Keep read-only diagnostics (`doctor --json`) on `<root>/status.json` and fixed launcher `<root>/bin/subqcl.cjs` without reading credentials.
4. **One-time secret delivery**: Generated initial passwords (`initial_password`) must be written once to a `0600` temp file (`password_file`) and deleted from the response payload. Never print plaintext secrets into stdout, MCP transcripts, previews, or receipts.
5. **Uncertain write protection**: On `unknown`/`pending` write outcomes or transport errors, automatically check the original `request_id` receipt (`operation=status`) and stop. Never auto-retry writes with a new `request_id` or mutated parameters.
6. **Safe local file delivery**: Billing ZIP downloads (`npm/src/delivery.ts`) must enforce `~/Downloads` target containment, non-overwrite (`wx`), `<= 32 MiB` size limit, exact `Content-Length` match, and ZIP header/EOCD verification. Support both alias and full route strings when matching admin billing operations.
7. **Publish-safe update notices**: Only surface upgrade notices from verified published npm releases (`available.json` fed by the authenticated device response header `X-Subqcl-Latest` or `update --check`), offering a release at most once per site per 24 hours and honoring `later` (7 days) and `skip`.
8. **Package hygiene**: Keep `npm/package.json` as a single dependency-free package (`"files": ["bin/cli.cjs", "skill/"]`) with no `preinstall`/`install`/`postinstall`/`prepare` lifecycle scripts.

## User-Facing Skill Rules (`skill/`)

- Keep `SKILL.md` concise; inject host-specific launchers at install time. Use `site list` for ambiguous requests. Require user selection for dev, pre or multiple sites unless an explicit default exists. Never probe other sites or infer a default from a login.
- Never instruct the assistant to read `.npmrc`, credential files, unrelated repos, or chat history.
- Keep user-facing replies free of internal tool names, error codes, raw flags, or internal field names (e.g., never present `runtime_verified: false` as a setup failure).
- Whenever you add or fix a behavioral rule in `skill/`, add a corresponding assertion in `npm/test_release.py`.
- Keep the tool surface stable (`44` personal tools + `2` admin tools in `npm/src/spec.json` unless a planned protocol change updates `npm/release.py` and the backend together).

## Required Verification & Release Order

Run the full verification suite before committing or handing off:

```bash
npm --prefix npm run verify
```

This runs build, `tsc --noEmit`, `verify.mjs` (50+ suite tests), `release.py bundle`, `test_release.py`, and packed-tarball verification.

Release sequence:
1. Update `npm/package.json`, `npm/package-lock.json`, and version references in `README.md`, `npm/README.md`, `INSTALL.md`, `INSTALL.en.md`.
2. Run `npm --prefix npm run verify` and ensure `git diff --check` is clean.
3. Sync `release/subqcl-site.zip` into the backend repository (`tools/sync_subqcl.py --local`) and pass its full `make test-assistant` gate **before** pushing a GitHub release tag or publishing to npm.
