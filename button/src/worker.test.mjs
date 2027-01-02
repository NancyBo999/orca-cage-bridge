import { assert, mockHost, mountWorker, test } from 'orca/testing'
import { activateWith } from './worker.mjs'

const id = '11111111-1111-4111-8111-111111111111'
const worktreeId = 'local-repo::/project with spaces'
const identity = 'wt2:local:33333333-3333-4333-8333-333333333333'
const context = { workspaceId: 'identity:' + identity, displayName: 'Example', branch: '', terminals: [] }
const focus = { worktreeId, host: 'local', tabHost: 'local', tabId: 'tab-a', sessionId: id,
  contentType: 'agent-session', agent: 'claude', provider: 'claude', stagedAt: null, fence: 5,
  configured: true, profile: 'local-default' }
const place = { orcaSessionId: id, worktreeId, hostId: 'local', kind: 'chat', agent: 'claude',
  state: 'done', mainAgentState: 'done', lastAssistantMessage: 'PRIVATE', title: 'PRIVATE' }
const current = { orcaSessionId: id, kind: 'chat', places: [place] }
const workspace = { worktree: { id: worktreeId, hostId: 'local', identity: { key: identity, executionHostId: 'local' },
  address: { environment: 'local', worktree: context.workspaceId } } }
const empty = { orcaSessionId: id, kind: 'chat', agent: 'claude', source: 'chat', limited: false, entries: [] }
const accepted = { status: 'accepted', receipt: { v: 1, kind: 'chat', orcaSessionId: id,
  requestId: '22222222-2222-4222-8222-222222222222', delivery: 'admitted_submitted', chat: { sessionId: id } } }

async function setup(opts = {}) {
  const host = mockHost({ results: { 'workspace.readContext': context, 'statusBar.update': {} } })
  const calls = []
  const api = {
    focus: async () => focus,
    pause: async () => {},
    cli: async (args) => {
      calls.push(args)
      switch (args.slice(0, 2).join(' ')) {
        case 'worktree show': return opts.workspace || workspace
        case 'agent show': return opts.current || current
        case 'agent read': return opts.empty || empty
        case 'agent send': return opts.send ? opts.send() : accepted
        default: throw Error('unexpected CLI call')
      }
    },
    ...opts.api
  }
  const worker = await mountWorker({ default: activateWith(api) }, { host })
  const press = () => worker.command('chooseProject', { id: 'ignore me', text: 'PRIVATE', args: ['--now'] })
  const sends = () => calls.filter(c => c[1] === 'send')
  const finish = async () => {
    assert.deepEqual(worker.refusals, [])
    assert.equal(JSON.stringify([host.calls, calls, worker.logs]).includes('PRIVATE'), false)
    await worker.deactivate()
  }
  return { host, worker, calls, press, sends, finish }
}

test('only a click can send, only to this Claude tab, and only the bare local command', async () => {
  const t = await setup()
  assert.deepEqual(t.calls, [])
  await t.press()
  assert.deepEqual(t.sends(), [['agent', 'send', 'orca_session_id:' + id, '--text', '选项目']])
  assert.equal(t.calls.some(c => c[1] === 'read'), false)
  assert.equal(t.host.callsOf('workspace.readContext').length >= 2, true)
  assert.equal(t.host.callsOf('statusBar.update').length >= 2, true)
  await t.finish()
})

test('a composer switch to Claude takes effect on the very first picker click', async () => {
  const switched = { ...focus, provider: 'codex', stagedAt: 12 }
  for (const blank of [false,true]) {
    const t = await setup({api: {focus: async () => switched},
      current: {...current, places: blank ? [] : [{...place, agent:'codex'}]},
      empty: {...empty, agent:'codex'} })
    await t.press()
    assert.deepEqual(t.sends(), [['agent','send','orca_session_id:' + id,'--text','选项目']])
    await t.finish()
  }
})

test('a click waits for the same tab to finish saving the new Claude choice', async () => {
  let settled = false
  const t = await setup({api: {focus: async () => settled ? {...focus,provider:'codex',stagedAt:12} :
    {...focus,provider:'codex',agent:'codex'}, pause:async()=>{settled=true}},
    current: {...current, places: [{...place, agent:'codex'}]} })
  await t.press()
  assert.equal(t.sends().length,1)
  await t.finish()
})

test('a pending switch away, invalid staged choice or another runtime cannot receive the picker', async () => {
  for (const change of [{agent:'codex',stagedAt:22}, {provider:'codex'}, {fence:10},
    {provider:'codex',stagedAt:11}, {stagedAt:23}]) {
    let n = 0
    const t = await setup({api: {focus: async () => ++n < 3 ? focus : {...focus,...change}}})
    await t.press()
    assert.deepEqual(t.sends(),[])
    await t.finish()
  }
})

test('no current workspace or an unverified active tab never falls back to another chat', async () => {
  for (const change of [{ agent: 'codex' }, { agent: 'antigravity' }, { contentType: 'terminal' },
    { host: 'ssh' }, { tabHost: 'remote' }, { sessionId: '../somewhere' }, { tabId: null },
    { configured: false }, { worktreeId: 'moved' }, { worktreeId: '' }, null]) {
    const t = await setup({ api: { focus: async () => change ? { ...focus, ...change } : null } })
    await t.press()
    assert.deepEqual(t.sends(), [])
    await t.finish()
  }
  const t = await setup()
  t.host.respond('workspace.readContext', null)
  await t.press()
  assert.deepEqual(t.calls, [])
  await t.finish()
})

test('refuses stale, ambiguous, remote, non-Claude and non-idle live state', async () => {
  for (const candidate of [
    { ...current, orcaSessionId: 'other' }, { ...current, kind: 'terminal' },
    { ...current, places: [place, place] }, { ...current, places: null },
    ...[{ kind: 'terminal' }, { hostId: 'ssh' }, { agent: 'codex' }, { orcaSessionId: 'other' },
      { worktreeId: 'elsewhere' }, { state: 'working' }, { state: 'blocked' }, { state: 'waiting' },
      { state: 'unknown' }, { mainAgentState: 'working' }].map(x => ({ ...current, places: [{ ...place, ...x }] }))
  ]) {
    const t = await setup({ current: candidate })
    await t.press()
    assert.deepEqual(t.sends(), [])
    await t.finish()
  }
})

test('empty chats can pick before their first task, only with proof the chat is empty', async () => {
  for (const change of [{}, { agent: 'codex' }, { entries: [{}] }, { entries: null }, { limited: true },
    { source: 'history' }, { orcaSessionId: 'other' }, { kind: 'terminal' }]) {
    const t = await setup({ current: { ...current, places: [] }, empty: { ...empty, ...change } })
    await t.press()
    assert.equal(t.sends().length, Object.keys(change).length === 0 ? 1 : 0)
    assert.equal(t.calls.some(c => c[1] === 'read' && c[3] === '--limit' && c[4] === '1'), true)
    await t.finish()
  }
})

test('a tab switch, changed profile or workspace change during the check cancels the click', async () => {
  for (const change of [{ tabId: 'b' }, { sessionId: '22222222-2222-4222-8222-222222222222' },
    { profile: 'other' }, { worktreeId: 'other' }, { agent: 'codex' }, { configured: false }]) {
    let n = 0
    const t = await setup({ api: { focus: async () => ++n === 1 ? focus : { ...focus, ...change } } })
    await t.press()
    assert.deepEqual(t.sends(), [])
    await t.finish()
  }
  const t = await setup({ api: { focus: async () => { t.host.respond('workspace.readContext', null); return focus } } })
  await t.press()
  assert.deepEqual(t.sends(), [])
  await t.finish()
})

test('mismatched workspace, identity or remote host is never trusted', async () => {
  for (const change of [{ id: 'other' }, { identity: { key: 'wt2:local:different', executionHostId: 'local' } },
    { hostId: 'remote' }, { address: { environment: 'remote' } }]) {
    const t = await setup({ workspace: { worktree: { ...workspace.worktree, ...change } } })
    await t.press()
    assert.deepEqual(t.sends(), [])
    await t.finish()
  }
})

test('double clicks coalesce and uncertain delivery is never retried or reported as selected', async () => {
  for (const [i, send] of [
    () => accepted, () => { throw Error('PRIVATE') }, () => ({}), () => ({ status: 'refused' }),
    () => ({ ...accepted, receipt: { ...accepted.receipt, delivery: 'admitted_queued' } }),
    () => ({ ...accepted, receipt: { ...accepted.receipt, orcaSessionId: 'another' } })
  ].entries()) {
    const t = await setup({ send })
    await Promise.all([t.press(), t.press()])
    assert.equal(t.sends().length, 1)
    const last = t.host.callsOf('statusBar.update').at(-1)
    assert.equal(last.text.includes('已选项目'), false)
    assert.equal(last.tone === 'warning', i > 0)
    await t.finish()
  }
})

test('a different tab during the initial save delay never receives the click', async () => {
  let selected = { ...focus, tabId: 'original', sessionId: '22222222-2222-4222-8222-222222222222' }
  const t = await setup({ api: {
    focus: async () => selected,
    pause: async () => { selected = focus }
  } })
  await t.press()
  assert.deepEqual(t.sends(), [])
  assert.equal(t.host.callsOf('statusBar.update').at(-1).text, '请核对聊天')
  await t.finish()
})

test('a switch while the live session is checked also cancels the click', async () => {
  let n = 0
  const t = await setup({ api: { focus: async () => ++n < 3 ? focus : { ...focus, tabId: 'different' } } })
  await t.press()
  assert.deepEqual(t.sends(), [])
  await t.finish()
})

test('unavailable profile and CLI show actionable status without echoing errors', async () => {
  for (const api of [{ focus: async () => null }, { cli: async () => { throw Error('PRIVATE') } }]) {
    const t = await setup({ api })
    await t.press()
    assert.deepEqual(t.sends(), [])
    assert.equal(t.host.callsOf('statusBar.update').at(-1).text, '无法读取 Orca 状态')
    await t.finish()
  }
})

test('the last preflight verifies the installed program and gives a bridge-specific hint', async () => {
  const checks = []
  const t = await setup({ api: { focus: async (_signal, verify = true) => {
    checks.push(verify)
    return { ...focus, configured: !verify }
  } } })
  await t.press()
  assert.deepEqual(checks, [false, false, true])
  assert.deepEqual(t.sends(), [])
  assert.equal(t.host.callsOf('statusBar.update').at(-1).text, '请检查桥接')
  await t.finish()
})

test('a cancelled preflight does not submit a message or leave a warning', async () => {
  const controller = new AbortController()
  let press, last, calls = 0
  activateWith({
    focus: async () => focus, pause: async () => controller.abort(),
    async cli() { calls++; throw Error('unexpected call') }
  })({
    host: { async call(method, input) {
      if (method === 'workspace.readContext') return context
      last = input
    } },
    commands: { register(_, handler) { press = () => handler({}, { signal: controller.signal }) } }
  })
  await press()
  assert.equal(calls, 0)
  assert.equal(last.text, '选择项目')
})

test('aborting after submission preserves uncertainty and prevents a second click', async () => {
  const controller = new AbortController()
  let sends = 0
  let press, last
  activateWith({
    focus: async () => focus, pause: async () => {},
    async cli(args) {
      if (args[1] === 'show') return args[0] === 'worktree' ? workspace : current
      if (args[1] === 'send') {
        sends++
        controller.abort()
        throw Error('PRIVATE')
      }
      throw Error('unexpected call')
    }
  })({
    host: { async call(method, input) {
      if (method === 'workspace.readContext') return context
      last = input
    } },
    commands: { register(_, handler) { press = signal => handler({}, { signal }) } }
  })
  await press(controller.signal)
  assert.equal(last.text, '请查看聊天')
  await press(new AbortController().signal)
  assert.equal(sends, 1)
})
