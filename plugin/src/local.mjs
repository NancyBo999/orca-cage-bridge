// Only fixed bridge operations. Never run a shell,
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

function decode(text) {
  try { return JSON.parse(text) } catch { return null }
}

export function parsePreview(text, directory) {
  const row = decode(text)
  if (!['ready','shared'].includes(row?.state) || row.path !== directory || !directory?.startsWith('/') ||
      !['normal','files'].includes(row.mode) || typeof row.stamp !== 'string' ||
      !/^[0-9a-f]{64}$/.test(row.stamp)) return null
  return {state: row.state, path: row.path, mode: row.mode, stamp: row.stamp}
}

export function parseUsage(text) {
  const row = decode(text)
  if (!['current','cached'].includes(row?.status)) return {status:'unavailable'}
  const data = {status: row.status}
  const now = Math.floor(Date.now()/1000)
  for (const name of ['fiveHour','sevenDay']) {
    const win = row[name]
    if (!win) continue
    const {used,observed,reset} = win
    if (Number.isFinite(used) && used >= 0 && used <= 100 && Number.isSafeInteger(observed) &&
        observed > 0 && observed <= now+60 && Number.isSafeInteger(reset) && reset > now &&
        reset > observed && reset <= now+8*86400) {
      data[name] = {used,observed,reset}
      if (now-observed > 900) data.status = 'cached'
    }
  }
  return data.fiveHour || data.sevenDay ? data : {status:'unavailable'}
}

async function run(directory, operation, signal, receipt) {
  const { homedir, uid } = userInfo()
  const bin = join(homedir, '.local/bin/orca-cage-claude')
  try {
    const info = await lstat(bin)
    if (!info.isFile() || info.uid !== uid || (info.mode & 0o022) || !(info.mode & 0o100)) return {code:'missing'}
  } catch {
    return {code:'missing'}
  }
  if (signal.aborted) return {code:'stale'}
  const timeout = receipt ? 55000 : operation === '--refresh-usage' ? 40000 : 17000
  return new Promise(resolve => {
    const child = execFile(bin, [operation], {
      cwd: directory || homedir, signal, encoding:'utf8', timeout, maxBuffer:1024*1024,
      env:{HOME:homedir,PATH:'/usr/bin:/bin:/usr/sbin:/sbin',LANG:'en_US.UTF-8'}
    }, (error, output, diagnostic) => {
      if (error) resolve({code:receipt?'unknown':classify(error.code,diagnostic)})
      else resolve({code:'ok',output})
    })
    child.stdin?.on('error',()=>{})
    child.stdin?.end(receipt ? JSON.stringify(receipt) : '')
  })
}

export const localProbe = {
  async list(signal) {
    const result = await run(null,'--projects',signal)
    if (result.code !== 'ok') return {code:result.code,paths:[],partial:false}
    return parseProjects(result.output)
  },
  async check(directory, signal) {
    if (!directory?.startsWith('/')) return 'stale'
    return (await run(directory,'--doctor',signal)).code
  },
  async preview(directory,signal) {
    if (!directory?.startsWith('/')) return null
    const result = await run(directory,'--panel-status',signal)
    return result.code === 'ok' ? parsePreview(result.output,directory) : null
  },
  async share(directory,id,stamp,signal) {
    if (!directory?.startsWith('/') || !id || !/^[a-f0-9]{64}$/.test(stamp)) return 'stale'
    const result = await run(directory,'--panel-share',signal,{workspaceId:id,stamp})
    if (result.code !== 'ok') return result.code
    const row = decode(result.output)
    if (row?.state === 'stale') return 'stale'
    return row?.state === 'shared' && row.path === directory && row.stamp === stamp ? 'ok' : 'unknown'
  },
  async usage(refresh,signal) {
    const result = await run(null,refresh ? '--refresh-usage' : '--usage',signal)
    return parseUsage(result.output)
  }
}
