// Only two fixed, non-interactive queries are allowed. Never run a shell,
// terminal text, a command from a workspace or a path supplied by the panel.
import { execFile } from 'node:child_process'
import { lstat } from 'node:fs/promises'
import { userInfo } from 'node:os'
import { join } from 'node:path'

export function classify(code, stderr = '') {
  if (code === 78 || code === 'EACCES' || code === 'ENOENT') return 'missing'
  if (code === 77) return stderr.includes('默认 Claude 账号') ? 'account' : 'mount'
  if (code === 69) return 'offline'
  return 'unavailable'
}

export function parseProjects(text) {
  const header = /^本机 Orca 与 Cage 共同可见的工作目录（(\d+) 个）/u.exec(text)
  if (!header) return { code: 'unavailable', paths: [], partial: false }
  const paths = new Set()
  for (const line of text.split('\n')) {
    if (!line.startsWith('  "')) continue
    try {
      const value = JSON.parse(line)
      if (typeof value === 'string' && value.startsWith('/') && !/[\u0000-\u001f\u007f]/u.test(value)) paths.add(value)
    } catch { /* Do not guess a malformed path. */ }
  }
  return {
    code: 'ok', paths: [...paths],
    partial: paths.size !== Number(header[1]) || text.includes('Orca 返回了部分工作区')
  }
}

async function run(directory, signal) {
  const { homedir, uid } = userInfo()
  const bin = join(homedir, '.local/bin/orca-cage-claude')
  try {
    const info = await lstat(bin)
    if (!info.isFile() || info.uid !== uid || (info.mode & 0o022) || !(info.mode & 0o100)) return {code: 'missing'}
  } catch {
    return {code: 'missing'}
  }
  const args = directory ? ['--doctor'] : ['--projects']
  return new Promise(resolve => {
    execFile(bin, args, {
      cwd: directory || homedir, signal, encoding: 'utf8', timeout: 17000, maxBuffer: 1024 * 1024,
      env: {HOME: homedir, PATH: '/usr/bin:/bin:/usr/sbin:/sbin', LANG: 'en_US.UTF-8'}
    }, (error, output, diagnostic) => {
      if (error) resolve({code: classify(error.code, diagnostic)})
      else resolve({code: 'ok', output})
    })
  })
}

export const localProbe = {
  async list(signal) {
    const result = await run(null, signal)
    if (result.code !== 'ok') return {code: result.code, paths: [], partial: false}
    return parseProjects(result.output)
  },
  async check(directory, signal) {
    if (!directory?.startsWith('/')) return 'stale'
    return (await run(directory, signal)).code
  }
}
