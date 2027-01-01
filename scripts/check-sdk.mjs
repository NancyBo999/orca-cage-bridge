// Verify the same SDK Orca ships, without yielding a user message.
import { query } from '/Applications/Orca.app/Contents/Resources/node_modules/@anthropic-ai/claude-agent-sdk/sdk.mjs'
import { execFileSync, spawn } from 'node:child_process'
import { randomUUID } from 'node:crypto'
import { once } from 'node:events'
import { realpathSync } from 'node:fs'
import { join } from 'node:path'
import { rejects } from 'node:assert/strict'
import { userInfo } from 'node:os'
import { fileURLToPath } from 'node:url'

if (!process.env.PROJECT) {
  console.error('请用 PROJECT 指定一个已在 Cage 中共享的项目。')
  process.exit(2)
}
const exe = fileURLToPath(new URL('../bin/orca-cage-claude', import.meta.url))
const cwd = realpathSync(process.env.PROJECT)
const env = {
  HOME: userInfo().homedir,
  PATH: '/usr/bin:/bin:/usr/sbin:/sbin',
  LANG: 'en_US.UTF-8',
}
let child, timer, session, finish
const done = new Promise(resolve => { finish = resolve })
async function* emptyInput() { await done }

try {
  execFileSync(exe, ['--doctor'], { cwd, env, stdio: ['ignore', 'inherit', 'inherit'], timeout: 35000 })
  session = query({
    prompt: emptyInput(),
    options: {
      cwd,
      env,
      pathToClaudeCodeExecutable: exe,
      permissionMode: 'default',
      sessionId: randomUUID(),
      persistSession: false,
      settingSources: [],
      tools: [],
      strictMcpConfig: true,
      canUseTool: async () => ({behavior: 'deny', message: 'Handshake only'}),
      extraArgs: {restricted: null, 'disable-slash-commands': null, 'replay-user-messages': null},
      spawnClaudeCodeProcess(spec) {
        if (child || spec.command !== exe || spec.cwd !== cwd) throw Error('Unexpected launch')
        child = spawn(exe, spec.args, {cwd, env, stdio: ['pipe', 'pipe', 'pipe']})
        return child
      },
    }
  })
  const timeout = new Promise((_, reject) => {
    timer = setTimeout(() => reject(Error('Handshake timed out')), 30000)
  })
  const hello = await Promise.race([session.initializationResult(), timeout])
  if (!hello?.account?.email || !hello?.models?.length) throw Error('No Cage account or models')
  // Old uploads trigger this on a provider switch, even without new files.
  // Use an invented path only. Neither this test nor the bridge opens it.
  const folder = join(env.HOME, 'Library/Application Support/orca/agent-session-attachments', randomUUID())
  await rejects(Promise.race([session.applyFlagSettings({permissions: {
    additionalDirectories: [folder], allow: [`Read(/${folder}/**)`]
  }}), timeout]), /Cage 未授权/)
  const choice = hello.models.find(m => m.value === 'claude-opus-5-6')
    ?? hello.models.find(m => typeof m.value === 'string' && m.value.startsWith('claude-'))
  if (!choice) throw Error('No explicit model ID in the live catalog')
  await Promise.race([session.setModel(choice.value), timeout])
  await Promise.race([session.applyFlagSettings({effortLevel: 'high'}), timeout])
  const after = await Promise.race([session.supportedModels(), timeout])
  if (!after?.length || child.exitCode !== null) throw Error('Control pipe closed')
  console.log('历史附件授权已单独拒绝 · 后续模型切换与强度调整正常')
  console.log('Claude Code', hello.claude_code_version, '· 模型选项', hello.models.length, '· 已识别 Cage 登录 · 用户消息 0 条')
} catch {
  console.error('Orca SDK 握手未通过，请检查 Cage、共享目录和 Orca 安装版本。')
  process.exitCode = 1
} finally {
  clearTimeout(timer)
  session?.close()
  finish()
  if (child && child.exitCode === null && child.signalCode === null) {
    const stop = setTimeout(() => child.kill('SIGTERM'), 2500)
    await once(child, 'exit').catch(() => {})
    clearTimeout(stop)
  }
}
