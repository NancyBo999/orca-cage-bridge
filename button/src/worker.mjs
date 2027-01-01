import { local } from './local.mjs'

const uuid = /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i
const ready = ['选择项目', '为当前 Claude 聊天选择 Cage 已共享的项目。不会切换 Orca 工作区。', 'accent']
const changed = ['请核对聊天', '没有确认当前本机 Claude 标签。请停留在目标聊天，稍后再点。']
const switchFirst = ['先切到 Claude', '请在当前聊天的模型菜单选择 Claude，再点「选择项目」。']
const busy = ['等 Claude 空闲', '请等当前回复、排队任务和审批结束后再选。']
const unknown = ['请查看聊天', '无法确认是否收到请求。请先查看聊天和 Mac 选择框，按钮不会自动重发。']

function checkTab(tab) {
  if (!tab || tab.host !== 'local' || tab.tabHost !== 'local' || !tab.worktreeId ||
      !tab.tabId || !tab.profile || !uuid.test(tab.sessionId)) return changed
  if (tab.contentType !== 'agent-session' || tab.agent !== 'claude') return switchFirst
  if (!tab.configured) return ['请检查桥接', '请使用独立桥接 1.3.x 或兼容的 1.x，Claude 启动参数应留空。']
  return null
}

async function verifyChat(api, tab, target, signal) {
  const session = await api.cli(['agent', 'show', target], signal)
  if (session.kind !== 'chat' || session.orcaSessionId !== tab.sessionId || !Array.isArray(session.places)) return changed
  if (session.places.length === 0) {
    // Orca 1.4.329 does not publish a status row until the first turn.
    // A closed or detached chat with any history must not be woken.
    const blank = await api.cli(['agent', 'read', target, '--limit', '1'], signal)
    return blank.kind === 'chat' && blank.source === 'chat' && blank.agent === 'claude' &&
      blank.orcaSessionId === tab.sessionId && blank.limited === false &&
      Array.isArray(blank.entries) && blank.entries.length === 0 ? null : changed
  }
  const [place] = session.places
  if (session.places.length !== 1 || place.orcaSessionId !== tab.sessionId || place.kind !== 'chat' ||
      place.hostId !== 'local' || place.agent !== 'claude' || place.worktreeId !== tab.worktreeId) return changed
  return place.state === 'done' && (place.mainAgentState === undefined || place.mainAgentState === 'done') ? null : busy
}

async function choose(orca, api, signal) {
  const context = () => orca.host.call('workspace.readContext', {}).then(c => c?.workspaceId)
  const workspace = await context()
  if (!workspace) return changed
  await api.pause(signal)
  const tab = await api.focus(signal)
  const refused = checkTab(tab)
  if (refused) return refused
  const stable = workspace.startsWith('identity:wt2:local:')
  if (!stable && workspace !== tab.worktreeId) return changed
  const key = stable ? workspace : 'id:' + tab.worktreeId
  const { worktree: w } = await api.cli(['worktree', 'show', '--worktree', key], signal)
  if (w?.id !== tab.worktreeId || w.hostId !== 'local' || w.address?.environment !== 'local' ||
      (stable && (w.identity?.executionHostId !== 'local' || 'identity:' + w.identity.key !== workspace))) return changed
  const target = 'orca_session_id:' + tab.sessionId
  const blocked = await verifyChat(api, tab, target, signal)
  if (blocked) return blocked

  // Recheck both the desktop's selected tab and the live plugin context.
  // Nothing from a prompt, a plugin command argument or the clipboard is sent.
  const [last, latest] = await Promise.all([api.focus(signal), context()])
  if (signal.aborted || latest !== workspace || checkTab(last) ||
      ['profile', 'worktreeId', 'tabId', 'sessionId'].some(k => last[k] !== tab[k])) return changed
  try {
    const answer = await api.cli(['agent', 'send', target, '--text', '选项目'], signal)
    if (answer.status === 'refused') return ['聊天未接收', '请确认 Claude 已空闲并且没有等待中的审批。']
    const r = answer.receipt
    if (answer.status !== 'accepted' || r?.kind !== 'chat' || r.v !== 1 || !uuid.test(r.requestId) ||
        r.orcaSessionId !== tab.sessionId || r.chat?.sessionId !== tab.sessionId) return unknown
    if (r.delivery === 'admitted_queued') return ['已排队', '聊天正忙。可在队列取消「选项目」，请勿重复点。']
    if (r.delivery !== 'admitted_submitted') return unknown
    return ['请在弹窗选择', '请核对 Mac 选择框，选定后以聊天里的 Cage 桥接回执为准。', 'accent']
  } catch {
    return unknown
  }
}

export function activateWith(api) {
  return function activate(orca) {
    let running = false
    let restore
    let cooldown = 0
    const show = ([text, tooltip, tone = 'warning']) =>
      orca.host.call('statusBar.update', { id: 'project', text, tooltip, tone }).catch(() => {})
    orca.commands.register('chooseProject', async (_ignored, { signal }) => {
      if (running || Date.now() < cooldown) return
      running = true
      clearTimeout(restore)
      try {
        await show(['正在核对…', '正在核对当前聊天和本机桥接。', 'accent'])
        const result = await choose(orca, api, signal).catch(() => changed)
        if (signal.aborted) return show(ready)
        await show(result)
        cooldown = Date.now() + 650
        restore = setTimeout(() => { void show(ready) }, 4200)
        restore.unref?.()
      } finally {
        running = false
      }
    })
  }
}

export default activateWith(local)
