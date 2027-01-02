import { assert, test } from 'orca/testing'
import { execFileSync, spawn } from 'node:child_process'
import { once } from 'node:events'
import { mkdtemp, mkdir, rm, symlink, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { readFocus, supportsPicker } from './local.mjs'

const sid = '10000000-0000-4000-8000-000000000001'
const active = { id: 'active', agentSessionAgent: 'claude', entityId: sid,
  executionHostId: 'local', contentType: 'agent-session', label: 'PRIVATE' }
const other = { ...active, id: 'other', agentSessionAgent: 'codex', entityId: 'other', lastFocusedAt: 9999999 }
const worktree = 'local::/spaces "and" 特殊字符'
const cli = '/Users/example/.local/bin/orca-cage-claude'
const literal = v => "'" + JSON.stringify(v).replaceAll("'", "''") + "'"

async function database(options = {}) {
  const dir = await mkdtemp(join(tmpdir(), "picker #? '测试-"))
  const profile = join(dir, 'profiles', 'local-default')
  await mkdir(profile, { recursive: true })
  const db = join(profile, 'profile-state.db')
  const domain = join(dir, 'agent-session-domain.db')
  const record = { schemaVersion: 2, sessionId: sid, provider: 'claude', lease: { runtimeFence: 7 },
    location: { workspaceId: worktree, executionHostId: 'local', wslDistro: null },
    lastTurn: { prompt: 'PRIVATE' }, ...options.record }
  execFileSync('/usr/bin/sqlite3', ['-batch', '-init', '/dev/null', domain], {
    input: 'CREATE TABLE agent_session_records(session_id TEXT PRIMARY KEY,record_json TEXT);' +
      'CREATE TABLE agent_session_tabs(tab_id TEXT,session_id TEXT);' +
      "INSERT INTO agent_session_records VALUES('" + sid + "'," + literal(record) + ');' +
      "INSERT INTO agent_session_tabs VALUES('active','" + sid + "');"
  })
  const index = join(dir, 'orca-profile-index.json')
  await writeFile(index, JSON.stringify({ activeProfileId: 'local-default' }))
  const settings = { agentCmdOverrides: { claude: cli }, agentDefaultArgs: {}, ...options.settings }
  const parts = [
    [['activeWorktreeId'], worktree],
    [['activeWorkspaceExecutionHostId'], 'local'],
    [['activeGroupIdByWorktree', worktree], 'right'],
    [['tabGroups', worktree], [{ id: 'left', activeTabId: 'other' }, { id: 'right', activeTabId: 'active' }]],
    [['unifiedTabs', worktree], options.tabs || [other, active]],
    [['unifiedTabs', 'unrelated'], [other]],
    [['activeTabIdByWorktree', worktree], 'other']
  ]
  const insert = parts.map(([key, v]) => "('workspaceSession'," + literal(key) + ',' + literal(v) + ')')
  execFileSync('/usr/bin/sqlite3', ['-batch', '-init', '/dev/null', db], {
    input: 'CREATE TABLE profile_state_documents(domain TEXT,payload TEXT);' +
      'CREATE TABLE profile_state_document_parts(domain TEXT,part_key TEXT,payload TEXT);' +
      "INSERT INTO profile_state_documents VALUES('settings'," + literal(settings) + ');' +
      'INSERT INTO profile_state_document_parts VALUES ' + insert.join(',') + ';'
  })
  return { dir, db, domain, index, focus: () => readFocus(dir, cli), cleanup: () => rm(dir, { recursive: true, force: true }) }
}

test('only the active group and its tab determine the target, never a label or last used time', async () => {
  const db = await database()
  try {
    const f = await db.focus()
    assert.deepEqual(f, { profile: 'local-default', worktreeId: worktree, host: 'local', tabHost: 'local',
      tabId: active.id, sessionId: sid, agent: 'claude', provider: 'claude', fence: 7, stagedAt: null,
      contentType: 'agent-session', configured: true })
    assert.equal(JSON.stringify(f).includes('PRIVATE'), false)
  } finally { await db.cleanup() }
})

test('the current model wins over the agent saved when the tab opened, in both directions', async () => {
  for (const [initial, provider] of [['codex','claude'], ['antigravity','claude'], ['claude','codex']]) {
    const db = await database({ tabs: [{ ...active, agentSessionAgent: initial }], record: {provider} })
    try {
      assert.equal((await db.focus())?.agent, provider)
    } finally { await db.cleanup() }
  }
})

test('the composer can stage the next provider before the first message after a switch', async () => {
  for (const [provider, agent] of [['codex','claude'], ['claude','antigravity']]) {
    const stagedTargetSelection = {agent, options: {model: 'PRIVATE'}, changedBy: {via:'composer', at: 12345}}
    const db = await database({ tabs: [{...active, agentSessionAgent: provider}], record: {provider, stagedTargetSelection} })
    try {
      const tab = await db.focus()
      assert.equal(tab?.agent, agent)
      assert.equal(tab?.provider, provider)
      assert.equal(tab?.stagedAt, 12345)
      assert.equal(JSON.stringify(tab).includes('PRIVATE'), false)
    } finally { await db.cleanup() }
  }
})

test('no fallback to a saved Claude label with unverified session or next provider', async () => {
  for (const record of [{provider:null}, {sessionId:'other'}, {schemaVersion:3},
    {location:{workspaceId:'elsewhere',executionHostId:'local'}},
    {location:{workspaceId:worktree,executionHostId:'ssh'}},
    {location:{workspaceId:worktree,executionHostId:'local',wslDistro:'remote'}},
    {stagedTargetSelection:{}}, {stagedTargetSelection:{agent:'claude',changedBy:{via:'settings',at:5}}},
    {lease:{runtimeFence:null}}]) {
    const db = await database({record})
    try { assert.equal(await db.focus(), null) } finally { await db.cleanup() }
  }
  const db = await database()
  try {
    execFileSync('/usr/bin/sqlite3', [db.domain, "UPDATE agent_session_tabs SET tab_id='other'"])
    assert.equal(await db.focus(), null)
    await rm(db.domain)
    assert.equal(await db.focus(), null)
    await symlink(db.db, db.domain)
    assert.equal(await db.focus(), null)
  } finally { await db.cleanup() }
})

test('missing or duplicate tab, incomplete profile and changed command fail closed', async () => {
  for (const options of [{ tabs: [other] }, { tabs: [active, active] },
    { settings: { agentCmdOverrides: { claude: 'claude' } } },
    { settings: { agentDefaultArgs: { claude: '--extra' } } }]) {
    const db = await database(options)
    try { assert.notEqual((await db.focus())?.configured, true) }
    finally { await db.cleanup() }
  }
})

test('only the exact opt-out for thinking progress is a supported launch override', async () => {
  for (const arg of ['--no-bridge-progress', '--no-bridge-progress --debug', ' --no-bridge-progress',
    '--no-bridge-progress=false', '--no-bridge-progress\n', ['--no-bridge-progress']]) {
    const db = await database({ settings: { agentDefaultArgs: { claude: arg } } })
    try { assert.equal((await db.focus())?.configured, arg === '--no-bridge-progress') }
    finally { await db.cleanup() }
  }
})

test('journal, symlink and escaping profile names are not accepted', async () => {
  const db = await database()
  try {
    await writeFile(db.db + '-wal', '')
    assert.equal(await db.focus(), null)
    await rm(db.db + '-wal')
    await writeFile(db.index, JSON.stringify({ activeProfileId: '../profiles/local-default' }))
    assert.equal(await db.focus(), null)
    await writeFile(db.index, JSON.stringify({ activeProfileId: 'local-default' }))
    await rm(db.db)
    await symlink(db.index, db.db)
    assert.equal(await db.focus(), null)
  } finally { await db.cleanup() }
})

test('a running Orca with an open WAL uses its committed view, not the older base file', async () => {
  const db = await database({ tabs: [other] })
  const sql = spawn('/usr/bin/sqlite3', ['-batch', '-init', '/dev/null', db.db])
  try {
    const key = literal(['unifiedTabs', worktree])
    const ready = once(sql.stdout, 'data', { signal: AbortSignal.timeout(3000) })
    sql.stdin.write('.output /dev/null\nPRAGMA journal_mode=WAL;\n' +
      'UPDATE profile_state_document_parts SET payload=' + literal([active]) + ' WHERE part_key=' + key + ';\n' +
      '.output stdout\n.print ready\n')
    await ready
    assert.equal((await db.focus())?.sessionId, sid)
  } finally {
    sql.stdin.end()
    if (sql.exitCode === null) await once(sql, 'exit')
    await db.cleanup()
  }
})

test('older or unrecognized bridges cannot receive a command', () => {
  for (const text of ['orca-cage-claude 1.3.1\n','orca-cage-claude 1.3.2\n','orca-cage-claude 1.10.0\n'])
    assert.equal(supportsPicker(text), true)
  for (const text of ['orca-cage-claude 1.2.0\n','orca-cage-claude 2.0.0\n','1.3.1','claude 1.3.1\n','orca-cage-claude 1.3.1\nx'])
    assert.equal(supportsPicker(text), false)
})
