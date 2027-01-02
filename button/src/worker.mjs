import { local, uuid } from './local.mjs'

const ready = ['选择项目', '为当前 Claude 聊天选择 Cage 已共享的项目。不会切换 Orca 工作区。', 'accent']
const changed = ['请核对聊天', '没有确认当前本机 Claude 标签。请停留在目标聊天，稍后再点。']
const unavailable = ['无法读取 Orca 状态', '请确认本机 Orca 已启动并使用默认数据目录。可在 Claude 聊天里单独发送「选项目」。']
const otherAgent = ['未检测到 Claude', '本次没有发送。请核对当前聊天的模型。如果已选 Claude，可直接在聊天里发送「选项目」。']
const busy = ['等 Claude 空闲', '请等当前回复、排队任务和审批结束后再选。']
const unknown = ['请查看聊天', '无法确认是否收到请求。请先查看聊天和 Mac 选择框，按钮不会自动重发。']

function checkTab(tab) {
  if (!tab) return unavailable
  if (tab.host !== 'local' || tab.tabHost !== 'local' || !tab.worktreeId ||
      !tab.tabId || !tab.profile || !uuid.test(tab.sessionId)) return changed
  if (tab.contentType !== 'agent-session' || !tab.provider || !Number.isSafeInteger(tab.fence)) return changed
  if (!tab.configured) return ['请检查桥接', '请使用 1.3.0 以上的 1.x 桥接，参数留空或只填 --no-bridge-progress。设置后新开 Claude 聊天。']
  return null
}

function checkSameTab(before, after, settling = false) {
  if (!after) return unavailable
  if (['profile', 'worktreeId', 'tabId', 'sessionId', 'contentType', 'provider', 'fence'].some(k => before[k] !== after[k])) return changed
  // Allow just the initial save of the user's Claude choice on this same
  // tab. After settling, even another selection of Claude invalidates it.
  if ((!settling || before.agent === 'claude') &&
      (before.agent !== after.agent || before.stagedAt !== after.stagedAt)) return changed
  if (after.agent !== 'claude') return otherAgent
  if (after.provider !== 'claude' && !Number.isSafeInteger(after.stagedAt)) return changed
  return checkTab(after)
}

async function verifyChat(api, tab, target, signal) {
  const session = await api.cli(['agent', 'show', target], signal)
  if (session.kind !== 'chat' || session.orcaSessionId !== tab.sessionId || !Array.isArray(session.places)) return changed
  if (session.places.length === 0) {
    // Orca 1.4.329 does not publish a status row until the first turn.
    // A closed or detached chat with any history must not be woken.
    const blank = await api.cli(['agent', 'read', target, '--limit', '1'], signal)
    return blank.kind === 'chat' && blank.source === 'chat' && blank.agent === tab.provider &&
      blank.orcaSessionId === tab.sessionId && blank.limited === false &&
      Array.isArray(blank.entries) && blank.entries.length === 0 ? null : changed
  }
  const [place] = session.places
  if (session.places.length !== 1 || place.orcaSessionId !== tab.sessionId || place.kind !== 'chat' ||
      place.hostId !== 'local' || place.agent !== tab.provider || place.worktreeId !== tab.worktreeId) return changed
  return place.state === 'done' && (place.mainAgentState === undefined || place.mainAgentState === 'done') ? null : busy
}

async function choose(orca, api, signal, submitting) {
  const context = () => orca.host.call('workspace.readContext', {}).then(c => c?.workspaceId)
  // Capture the click before the save delay. Waiting first could silently
  // redirect a click to another Claude tab in this very same workspace.
  const [initial, workspace] = await Promise.all([api.focus(signal, false), context()])
  if (!workspace || signal.aborted) return changed
  const refused = checkTab(initial)
  if (refused) return refused
  const stable = workspace.startsWith('identity:wt2:local:')
  if (!stable && workspace !== initial.worktreeId) return changed
  await api.pause(signal)
  if (signal.aborted) return changed
  const tab = await api.focus(signal, false)
  const moved = checkSameTab(initial, tab, true)
  if (moved || signal.aborted) return moved || changed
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
  if (signal.aborted || latest !== workspace) return changed
  const mismatch = checkSameTab(tab, last)
  if (mismatch) return mismatch
  try {
    submitting()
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
      if (signal.aborted || running || Date.now() < cooldown) return
      running = true
      clearTimeout(restore)
      try {
        let attempted = false
        const operation = choose(orca, api, signal, () => { attempted = true })
          .catch(() => attempted ? unknown : unavailable)
        await show(['正在核对…', '正在核对当前聊天和本机桥接。', 'accent'])
        const result = await operation
        // Cancelling the CLI cannot retract an already submitted message.
        if (signal.aborted && !attempted) return show(ready)
        await show(result)
        cooldown = Date.now() + (result === unknown ? 4200 : 650)
        restore = setTimeout(() => { void show(ready) }, 4200)
        restore.unref?.()
      } finally {
        running = false
      }
    })
  }
}

export default activateWith(local)
