// All process invocations use fixed executables, a clean environment and no shell.
// The plugin receives a workspace ID, but Orca's command API has no chat-tab ID.
import { execFile } from 'node:child_process'
import { lstat, readFile } from 'node:fs/promises'
import { userInfo } from 'node:os'
import { join } from 'node:path'
import { setTimeout as delay } from 'node:timers/promises'
import { pathToFileURL } from 'node:url'
import { promisify } from 'node:util'

const run = promisify(execFile)
const { homedir, uid } = userInfo()
const root = join(homedir, 'Library/Application Support/orca')
const bridge = join(homedir, '.local/bin/orca-cage-claude')
const orca = '/Applications/Orca.app/Contents/Resources/bin/orca'
const env = { HOME: homedir, PATH: '/usr/bin:/bin:/usr/sbin:/sbin', LANG: 'en_US.UTF-8' }

async function output(file, args, signal, timeout = 3000) {
  const result = await run(file, args, {
    cwd: homedir, env, signal, timeout, maxBuffer: 512 * 1024, encoding: 'utf8'
  })
  return result.stdout
}

// Only read the selected group and tab, plus the two Claude launch settings.
// Tabs can move, so never derive the session from a tab ID, title or timestamp.
// Part keys are JSON arrays. No values from the workspace enter the SQL.
const selectedTab = `
WITH part AS (
  SELECT part_key, payload FROM profile_state_document_parts WHERE domain = 'workspaceSession'
), active AS (
  SELECT json_extract(w.payload, '$') AS wid, json_extract(h.payload, '$') AS host
  FROM part w, part h
  WHERE w.part_key = json_array('activeWorktreeId')
    AND h.part_key = json_array('activeWorkspaceExecutionHostId')
), focused AS (
  SELECT wid, host, json_extract(g.value, '$.activeTabId') AS tid
  FROM active, part a, part gs, json_each(gs.payload) g
  WHERE a.part_key = json_array('activeGroupIdByWorktree', wid)
    AND gs.part_key = json_array('tabGroups', wid)
    AND json_extract(g.value, '$.id') = json_extract(a.payload, '$')
)
SELECT wid AS worktreeId, host, tid AS tabId,
       json_extract(t.value, '$.entityId') AS sessionId,
       json_extract(t.value, '$.agentSessionAgent') AS agent,
       json_extract(t.value, '$.executionHostId') AS tabHost,
       json_extract(t.value, '$.contentType') AS contentType,
       json_extract(s.payload, '$.agentCmdOverrides.claude') AS command,
       coalesce(json_extract(s.payload, '$.agentDefaultArgs.claude'), '') IN ('', '--no-bridge-progress') AS clean
FROM focused, part ts, json_each(ts.payload) t, profile_state_documents s
WHERE s.domain = 'settings' AND ts.part_key = json_array('unifiedTabs', wid)
  AND json_extract(t.value, '$.id') = tid
LIMIT 2;`

async function safeFile(path) {
  const st = await lstat(path, { bigint: true })
  if (!st.isFile() || Number(st.uid) !== uid || (st.mode & 0o022n)) throw Error('unsafe file')
  return st
}

async function optionalFile(path) {
  try { return await safeFile(path) }
  catch (e) { if (e.code === 'ENOENT') return null; throw e }
}

async function snapshot(path) {
  // A live WAL can contain a newer tab. Open it normally, read-only, only
  // when Orca already created both side files. Without them, immutable mode
  // prevents SQLite creating files. Reject changes across either read.
  const [db, wal, shm, journal] = await Promise.all([
    safeFile(path), optionalFile(path + '-wal'), optionalFile(path + '-shm'), optionalFile(path + '-journal')
  ])
  if (journal || Boolean(wal) !== Boolean(shm)) throw Error('profile busy')
  const stamp = st => st && [st.dev, st.ino, st.size, st.mtimeNs, st.ctimeNs].join('/')
  return { wal: Boolean(wal), id: [stamp(db), stamp(wal), shm?.ino].join(':') }
}

export async function readFocus(directory, expected, signal) {
  try {
    const index = join(directory, 'orca-profile-index.json')
    const indexStat = await safeFile(index)
    if (indexStat.size > 1024n * 1024n) return null
    const profile = JSON.parse(await readFile(index, 'utf8')).activeProfileId
    if (typeof profile !== 'string' || !/^[a-zA-Z0-9_-]{1,128}$/.test(profile)) return null
    const db = join(directory, 'profiles', profile, 'profile-state.db')
    const before = await snapshot(db)
    const uri = pathToFileURL(db).href + (before.wal ? '?mode=ro' : '?mode=ro&immutable=1')
    const rows = JSON.parse(await output('/usr/bin/sqlite3', [
      '-batch', '-init', '/dev/null', '-safe', '-readonly', '-json', uri, selectedTab
    ], signal))
    if (!Array.isArray(rows) || rows.length !== 1 || (await snapshot(db)).id !== before.id) return null
    if ((await safeFile(index)).ctimeNs !== indexStat.ctimeNs) return null
    const { command, clean, ...tab } = rows[0]
    return { ...tab, profile, configured: command === expected && clean === 1 }
  } catch {
    return null
  }
}

export function supportsPicker(text) {
  const v = /^orca-cage-claude 1\.(\d+)\.\d+\n$/.exec(text)
  return v !== null && Number(v[1]) >= 3
}

export const local = {
  // Let the desktop finish saving a tab switch before checking the selection.
  pause: signal => delay(450, undefined, { signal }),
  async focus(signal, verifyBinary = true) {
    const tab = await readFocus(root, bridge, signal)
    if (verifyBinary && tab?.configured && tab.agent === 'claude') {
      try {
        const st = await safeFile(bridge)
        tab.configured = Boolean(st.mode & 0o100n) && supportsPicker(await output(bridge, ['--bridge-version'], signal))
      } catch { tab.configured = false }
    }
    return tab
  },
  async cli(args, signal) {
    const data = JSON.parse(await output(orca, [...args, '--environment', 'local', '--json'], signal, 4000))
    if (data.ok !== true || !data.result) throw Error('unavailable')
    return data.result
  }
}
