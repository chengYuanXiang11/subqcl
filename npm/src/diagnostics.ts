import { Data, Failure, fail, object } from './core'

// The CLI contract is independent of HTTP status and MCP's JSON-RPC envelopes.
export const exitCodes = {
  ok: 0,
  general: 1,
  validation: 2,
  config: 3,
  auth: 4,
  api: 5,
  network: 6,
  install: 8,
}
const categories = new Map<string, number>()
function group(exit: number, names: string) {
  for (const name of names.split(/\s+/)) categories.set(name, exit)
}
group(exitCodes.validation, 'invalid_arguments invalid_environment model_required narrow_time_range')
group(
  exitCodes.config,
  'config_conflict configuration_changed device_busy different_project host_managed_mcp invalid_store project_not_private recovery_required snapshot_ambiguous snapshot_required unsafe_config already_restored',
)
group(
  exitCodes.auth,
  'login_required admin_login_required admin_required sensitive_access_required insufficient_scope access_denied access_expired expired_token invalid_grant invalid_token account_not_saved account_slot_occupied identity_mismatch device_changed wrong_slot authorization_pending authorization_replaced module_wait_ended',
)
group(
  exitCodes.api,
  'operation_unconfirmed operation_rejected internal_error target_not_found protocol_error response_too_large operation_failed model_unavailable usage_changed protocol_mismatch protocol_unverified empty_completion rate_limited confirmation_required device_limit_exceeded device_daily_limit_exceeded admin_web_required',
)
group(exitCodes.network, 'network_error poll_timeout production_unavailable')
group(
  exitCodes.install,
  'invalid_release mcp_discovery_failed mcp_start_failed npm_unavailable npm_operation_failed setup_unavailable install_failed update_verification_failed',
)
export function exitCode(d: Data) {
  const code = d.poll_error || d.error
  return (
    categories.get(code) ??
    (d.http_status === 401 || d.http_status === 403
      ? exitCodes.auth
      : d.http_status || d.poll_error
        ? exitCodes.api
        : exitCodes.general)
  )
}

// Never return free-form messages, raw causes, hostnames, requests or headers.
export function networkFailure(e: unknown, hint?: string): never {
  if (e instanceof Failure) throw e
  const cause = object(e) && object(e.cause) ? e.cause : e
  const code = object(cause) ? cause.code : undefined
  const diagnostic: Data = { retry: false, network_stage: 'transport' }
  if (object(e) && (e.name === 'TimeoutError' || e.name === 'AbortError'))
    Object.assign(diagnostic, { network_stage: 'timeout', network_code: 'ETIMEDOUT' })
  else if (typeof code === 'string' && /^[A-Z][A-Z0-9_]{1,63}$/.test(code)) {
    const stage = /^(ENOTFOUND|EAI_AGAIN|EAI_FAIL)$/.test(code)
      ? 'dns'
      : /^(ETIMEDOUT|UND_ERR_(CONNECT|HEADERS|BODY)_TIMEOUT)$/.test(code)
        ? 'timeout'
        : /^(ERR_TLS_|ERR_SSL_|CERT_|DEPTH_ZERO_SELF_SIGNED_CERT|SELF_SIGNED_CERT_IN_CHAIN|UNABLE_TO_VERIFY_LEAF_SIGNATURE|UNABLE_TO_GET_ISSUER_CERT)/.test(
              code,
            )
          ? 'tls'
          : /^(EHOSTUNREACH|ENETUNREACH|ECONNREFUSED|ECONNRESET|EPIPE|UND_ERR_SOCKET)$/.test(code)
            ? 'connection'
            : undefined
    if (stage) Object.assign(diagnostic, { network_stage: stage, network_code: code })
  }
  if (hint) diagnostic.hint = hint
  fail('network_error', diagnostic)
}
