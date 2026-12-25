import os from 'node:os'
import path from 'node:path'
import fs from 'node:fs'
import { execFileSync } from 'node:child_process'
import { Context, hash, version } from './core'

function nativeId() {
  const read = (file: string, args: string[]) =>
    execFileSync(file, args, {
      timeout: 1500,
      encoding: 'utf8',
      windowsHide: true,
      stdio: ['ignore', 'pipe', 'ignore'],
      maxBuffer: 128 * 1024,
    })
  try {
    if (process.platform === 'darwin')
      return /"IOPlatformUUID"\s*=\s*"([a-fA-F0-9-]+)"/.exec(
        read('/usr/sbin/ioreg', ['-rd1', '-c', 'IOPlatformExpertDevice']),
      )?.[1]
    if (process.platform === 'win32')
      return /MachineGuid\s+REG_SZ\s+([a-fA-F0-9-]+)/i.exec(
        read(path.join(process.env.SystemRoot || 'C:\\Windows', 'System32', 'reg.exe'), [
          'query',
          'HKLM\\SOFTWARE\\Microsoft\\Cryptography',
          '/v',
          'MachineGuid',
          '/reg:64',
        ]),
      )?.[1]
    if (process.platform === 'linux')
      for (const file of ['/etc/machine-id', '/var/lib/dbus/machine-id'])
        if (fs.existsSync(file)) return fs.readFileSync(file, 'utf8').trim()
  } catch {
    /* A machine label is optional even with restricted system tools. */
  }
}

// Only opt-in device pairing may access the native identifier or hostname.
// The identifying hint is scoped to this installation and site. Never use it for authentication.
export function deviceInfo(c: Context, installation: string, share: boolean) {
  const data: Record<string, string> = { cli_version: version }
  if (['linux', 'darwin', 'win32'].includes(process.platform)) data.platform = process.platform
  if (share) {
    const hostname = os.hostname().split('.')[0]
    if (/^[a-zA-Z0-9_-]{1,63}$/.test(hostname)) data.hostname = hostname
    const id = nativeId()?.replaceAll('-', '').toLowerCase()
    if (id && /^[0-9a-f]{32}$/.test(id) && !/^0+$/.test(id))
      data.device_fingerprint = hash([c.site, installation, process.platform, id].join('\0'))
  }
  return data
}
