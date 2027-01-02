#!/usr/bin/env node
'use strict'

const { spawn } = require('node:child_process')
const { createHash } = require('node:crypto')
const fs = require('node:fs')
const os = require('node:os')
const path = require('node:path')
const { version } = require('./package.json')

const ROOT_NAME = `Orca-Cage-Bridge-${version}-macOS`
const INSTALLER = '安装或更新.command'
const BUTTON = '启用选择项目按钮.command'
const TASKS = {
  install: { script: INSTALLER, args: [] },
  verify: { script: INSTALLER, args: ['--check'] },
  button: { script: BUTTON, args: [] },
  panel: { script: BUTTON, args: ['--panel'] }
}

const HELP = `Orca Cage Bridge ${version}

用法：orca-cage-bridge <命令>

  install      安装或更新桥接
  verify       校验安装包、架构与签名，不执行安装
  button       启用 Orca 底部的「选择项目」按钮，需要在 Mac 上确认
  panel        启用 Claude Cage 侧栏、当前项目共享与用量显示，需要在 Mac 上确认
  help         显示帮助
  --version    显示 npm 安装工具版本

Orca 里填写安装后显示的完整路径，末尾应是 /.local/bin/orca-cage-claude。
自检已安装的桥接请用 "$HOME/.local/bin/orca-cage-claude" --check。
`

let child = null
let interrupted = null

function onSignal(signal) {
  interrupted = interrupted || signal
  // Ctrl+C in a terminal already reaches the whole foreground process group.
  if (child && !(signal === 'SIGINT' && process.stdin.isTTY)) child.kill(signal)
}

function signalCode(signal) {
  return 128 + (os.constants.signals[signal] || 0)
}

function run(file, args, cwd, interactive = false) {
  return new Promise((resolve, reject) => {
    // Only optional desktop plugins use the interactive approval flow.
    const stdio = interactive ? 'inherit' : ['ignore', 'inherit', 'inherit']
    child = spawn(file, args, { cwd, stdio, shell: false })
    child.once('error', error => {
      child = null
      reject(error)
    })
    child.once('exit', (code, signal) => {
      child = null
      resolve(signal ? signalCode(signal) : code)
    })
  })
}

function checkSystem(name) {
  if (process.platform !== 'darwin' || !['arm64', 'x64'].includes(process.arch)) {
    throw new Error('仅支持 macOS arm64 或 x64。请在 Mac 终端运行，不要在 Cage 内运行。')
  }
  if (Number(process.versions.node.split('.')[0]) < 18) {
    throw new Error('需要 Node.js 18 或更高版本。')
  }
  if (process.getuid() === 0) {
    throw new Error('请用日常 Mac 账户运行，不要使用 sudo。')
  }
  if ((name === 'button' || name === 'panel') && !(process.stdin.isTTY && process.stdout.isTTY)) {
    throw new Error('启用插件需要在交互终端中运行，以便阅读权限并确认。')
  }
}

function readBundle() {
  let digest
  let data
  try {
    for (const item of ['digest.txt', 'bundle.zip']) {
      if (!fs.lstatSync(path.join(__dirname, item)).isFile()) throw new Error()
    }
    digest = fs.readFileSync(path.join(__dirname, 'digest.txt'), 'utf8')
    data = fs.readFileSync(path.join(__dirname, 'bundle.zip'))
  } catch {
    throw new Error('安装包不完整，请重新取得 .tgz 文件。')
  }
  if (!/^[a-f0-9]{64}\n?$/.test(digest)) throw new Error('digest.txt 格式不正确，已停止。')
  digest = digest.trim()
  if (createHash('sha256').update(data).digest('hex') !== digest) {
    throw new Error('安装包校验未通过，已停止。请重新取得 .tgz 文件。')
  }
  return data
}

async function runTask(name) {
  const task = TASKS[name]
  checkSystem(name)
  process.umask(0o077)
  const data = readBundle()
  const stage = fs.mkdtempSync(path.join(fs.realpathSync(os.tmpdir()), 'orca-cage-bridge-'))
  try {
    // Unpack a private copy of the exact bytes that were checked.
    const zip = path.join(stage, 'bundle.zip')
    const unpacked = path.join(stage, 'files')
    fs.writeFileSync(zip, data, { mode: 0o600, flag: 'wx' })
    fs.mkdirSync(unpacked, { mode: 0o700 })
    const status = await run('/usr/bin/ditto', ['-x', '-k', zip, unpacked], stage)
    if (interrupted) return signalCode(interrupted)
    if (status !== 0) throw new Error(`解压失败，ditto 退出码 ${status}。`)

    const script = path.join(ROOT_NAME, task.script)
    const names = fs.readdirSync(unpacked)
    if (names.length !== 1 || names[0] !== ROOT_NAME ||
        !fs.lstatSync(path.join(unpacked, ROOT_NAME)).isDirectory() ||
        !fs.lstatSync(path.join(unpacked, script), { throwIfNoEntry: false })?.isFile()) {
      throw new Error('安装包目录结构不正确，已停止。')
    }

    // Orca copies local plugins into its own store on installation.
    // Let a signal received during synchronous file work reach its handler.
    await new Promise(resolve => setImmediate(resolve))
    if (interrupted) return signalCode(interrupted)
    return await run('/bin/zsh', ['-f', path.join(unpacked, script), ...task.args],
      path.join(unpacked, ROOT_NAME), (name === 'button' || name === 'panel'))
  } finally {
    try {
      fs.rmSync(stage, { recursive: true, force: true })
    } catch {
      console.error(`临时目录未能清理，可稍后手动删除：${stage}`)
    }
  }
}

async function main(args) {
  const [name = 'help', ...extra] = args
  if (extra.length) {
    console.error('参数过多。运行 orca-cage-bridge help 查看用法。')
    return 2
  }
  if (['help', '--help', '-h'].includes(name)) {
    process.stdout.write(HELP)
    return 0
  }
  if (['--version', '-v'].includes(name)) {
    console.log(version)
    return 0
  }
  if (!Object.hasOwn(TASKS, name)) {
    console.error('未知命令。运行 orca-cage-bridge help 查看用法。')
    return 2
  }
  for (const signal of ['SIGINT', 'SIGTERM', 'SIGHUP']) process.on(signal, onSignal)
  return runTask(name)
}

main(process.argv.slice(2)).then(code => {
  process.exitCode = code
}, error => {
  console.error(error.message)
  process.exitCode = 1
})
