'use strict'

const test = require('node:test')
const assert = require('node:assert/strict')
const fs = require('node:fs')
const os = require('node:os')
const path = require('node:path')
const { spawn, spawnSync, execFileSync } = require('node:child_process')
const { createHash } = require('node:crypto')
const { once } = require('node:events')
const { version } = require('../npm/package.json')

// Use real ditto, a private temp root and harmless launchers. No local
// application, user installation or live plugin command is invoked.
function fixture(t) {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'npm bridge 测试-'))
  t.after(() => fs.rmSync(root, { recursive: true, force: true }))
  for (const file of ['package.json', 'cli.cjs']) {
    fs.copyFileSync(path.resolve(__dirname, '../npm', file), path.join(root, file))
  }
  const cli = path.join(root, 'cli.cjs')
  const tmp = path.join(root, 'scratch')
  const env = { HOME: root, TMPDIR: tmp, LANG: 'en_US.UTF-8', PATH: '/usr/bin:/bin' }
  fs.mkdirSync(tmp)
  const run = (...args) => spawnSync(process.execPath, [cli, ...args], {
    cwd: root, env, encoding: 'utf8', timeout: 10000
  })
  const zip = path.join(root, 'bundle.zip')
  const digest = path.join(root, 'digest.txt')
  const pack = (name = 'Orca-Cage-Bridge-' + version + '-macOS') => {
    const source = path.join(root, name)
    fs.mkdirSync(source)
    fs.writeFileSync(path.join(source, '安装或更新.command'), [
      'set -eu',
      'if [[ -e "$HOME/interrupt" ]]; then echo READY; exec /bin/sleep 10; fi',
      'printf "installer %d %s\\n" "$#" "$*"',
      'exit 37'
    ].join('\n'), { mode: 0o700 })
    fs.writeFileSync(path.join(source, '启用选择项目按钮.command'),
      '[[ -t 0 && -t 1 ]] || exit 5; if [[ $# == 0 ]]; then echo BUTTON_OK; elif [[ $# == 1 && "$1" == --panel ]]; then echo PANEL_OK; else exit 6; fi\n', { mode: 0o700 })
    execFileSync('/usr/bin/ditto', ['-c', '-k', '--norsrc', '--keepParent', source, zip])
    fs.writeFileSync(digest, createHash('sha256').update(fs.readFileSync(zip)).digest('hex') + '\n')
  }
  const clean = () => assert.deepEqual(fs.readdirSync(tmp), [])
  return { run, pack, zip, digest, root, cli, clean, env }
}

test('help and version do not require an archive', t => {
  const f = fixture(t)
  assert.match(f.run().stdout, /verify/)
  assert.match(f.run('--help').stdout, /button/)
  assert.equal(f.run('--version').stdout.trim(), version)
  f.clean()
})

test('unknown commands, extra arguments and inherited names never run', t => {
  const f = fixture(t)
  for (const cmd of [['other'], ['__proto__'], ['constructor'], ['install', '--extra'], ['button', '--approve'], ['panel','--approve']]) {
    assert.equal(f.run(...cmd).status, 2)
  }
  f.clean()
})

test('missing, malformed, corrupted and linked package inputs stop before extraction', t => {
  const f = fixture(t)
  assert.match(f.run('install').stderr, /不完整/)
  f.pack()
  fs.appendFileSync(f.zip, 'unexpected')
  assert.match(f.run('install').stderr, /校验未通过/)
  fs.writeFileSync(f.digest, 'not a checksum')
  assert.match(f.run('verify').stderr, /格式不正确/)
  fs.renameSync(f.zip, f.zip + '.saved')
  fs.symlinkSync(f.zip + '.saved', f.zip)
  assert.match(f.run('verify').stderr, /不完整/)
  f.clean()
})

test('the root folder must match the CLI version', t => {
  const f = fixture(t)
  f.pack('other')
  assert.match(f.run('install').stderr, /目录结构/)
  f.clean()
})

test('verify and install pass only the intended arguments and propagate exit status', t => {
  const f = fixture(t)
  f.pack()
  const check = f.run('verify')
  assert.equal(check.status, 37, check.stderr)
  assert.equal(check.stdout, 'installer 1 --check\n')
  const install = f.run('install')
  assert.equal(install.status, 37, install.stderr)
  assert.equal(install.stdout, 'installer 0 \n')
  f.clean()
})

test('button needs a terminal and hands off to the interactive launcher without approving', t => {
  const f = fixture(t)
  f.pack()
  assert.match(f.run('button').stderr, /交互终端/)
  assert.match(f.run('panel').stderr, /交互终端/)
  const pty = [
    'import os, pty, select, subprocess, sys',
    'master, slave = pty.openpty()',
    'child = subprocess.run(sys.argv[1:], stdin=slave, stdout=slave, timeout=6)',
    'if select.select([master], [], [], 1)[0]: print(os.read(master, 256).decode())',
    'sys.exit(child.returncode)'
  ].join('\n')
  const button = spawnSync('/usr/bin/python3', ['-c', pty, process.execPath, f.cli, 'button'],
    { cwd: f.root, env: f.env, encoding: 'utf8', timeout: 10000 })
  assert.equal(button.status, 0, button.stderr)
  assert.match(button.stdout, /BUTTON_OK/, button.stderr)
  const panel = spawnSync('/usr/bin/python3', ['-c', pty, process.execPath, f.cli, 'panel'],
    { cwd: f.root, env: f.env, encoding: 'utf8', timeout: 10000 })
  assert.equal(panel.status, 0, panel.stderr)
  assert.match(panel.stdout, /PANEL_OK/, panel.stderr)
  f.clean()
})

test('an interrupted launcher exits with its signal code and leaves no files', { timeout: 15000 }, async t => {
  const f = fixture(t)
  f.pack()
  fs.writeFileSync(path.join(f.root, 'interrupt'), '')
  const child = spawn(process.execPath, [f.cli, 'install'], { cwd: f.root, env: f.env })
  const done = once(child, 'close')
  child.stdout.once('data', () => child.kill('SIGINT'))
  assert.deepEqual(await done, [130, null])
  f.clean()
})
