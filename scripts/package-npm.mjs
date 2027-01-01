// Pack only the reviewed CLI and an already built macOS archive.
// The source manifest is private to prevent publishing a checkout by mistake.
import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import * as fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const root = fileURLToPath(new URL('../', import.meta.url))
const dist = path.join(root, 'dist')
const packageName = 'orca-cage-bridge'
const cli = 'cli.cjs'
const manifest = 'package.json'
const read = name => {
  const file = path.join(root, name)
  assert(fs.lstatSync(file).isFile(), 'Expected a regular file: ' + name)
  return fs.readFileSync(file)
}
const digest = data => createHash('sha256').update(data).digest('hex')
const version = /^var version = "(\d+\.\d+\.\d+)"$/m.exec(read('bridge.go').toString())?.[1]
assert(version, 'No release version found')
const meta = JSON.parse(read('npm/' + manifest))
assert.equal(meta.name, packageName)
assert.equal(meta.version, version, 'CLI and bridge versions differ')
assert.equal(meta.private, true)
assert.deepEqual(meta.bin, { [packageName]: cli })
for (const key of ['scripts', 'dependencies', 'optionalDependencies', 'peerDependencies', 'bundledDependencies']) {
  assert(!Object.hasOwn(meta, key), 'Unexpected npm field: ' + key)
}
delete meta.private

assert(fs.lstatSync(dist).isDirectory(), 'Run make package first')
const zip = 'Orca-Cage-Bridge-' + version + '-macOS.zip'
const body = read('dist/' + zip)
const hash = digest(body)
assert.equal(read('dist/' + zip + '.sha256').toString().trim(), hash + '  ' + zip)
const files = new Map([
  [manifest, JSON.stringify(meta, null, 2) + '\n'],
  ['LICENSE', read('LICENSE')],
  ['README.md', read('npm/README.md')],
  [cli, read('npm/' + cli)],
  ['bundle.zip', body],
  ['digest.txt', hash + '\n']
])

const work = fs.mkdtempSync(path.join(dist, '.npm-'))
try {
  const stage = path.join(work, 'package')
  const prefix = path.join(work, 'test prefix')
  fs.mkdirSync(stage, { mode: 0o700 })
  for (const [name, contents] of files) {
    const file = path.join(stage, name)
    fs.writeFileSync(file, contents, { flag: 'wx' })
    fs.chmodSync(file, name === cli ? 0o755 : 0o644)
  }
  const options = {
    cwd: stage, encoding: 'utf8',
    env: {
      PATH: process.env.PATH, HOME: work, TMPDIR: work, LANG: 'en_US.UTF-8',
      npm_config_userconfig: path.join(work, 'empty.npmrc'),
      npm_config_cache: path.join(work, 'cache'), npm_config_update_notifier: 'false'
    }
  }
  const [packed] = JSON.parse(execFileSync('npm', ['pack', '--ignore-scripts', '--offline', '--json'], options))
  const name = packageName + '-' + version + '.tgz'
  assert.equal(packed.filename, name)
  assert.deepEqual(packed.files.map(f => f.path).sort(), [...files.keys()].sort())
  const archive = path.join(stage, name)
  const members = execFileSync('/usr/bin/tar', ['-tzf', archive], options).trim().split('\n')
  assert.deepEqual(members.sort(), [...files.keys()].map(f => 'package/' + f).sort())

  // Install into an empty prefix offline. Exercise only the read-only commands.
  execFileSync('npm', ['install', '--global', '--prefix', prefix, '--offline', '--ignore-scripts',
    '--no-audit', '--no-fund', archive], { ...options, cwd: work })
  const tool = path.join(prefix, 'bin', packageName)
  const installed = path.join(prefix, 'lib', 'node_modules', packageName)
  for (const [file, contents] of files) {
    const after = fs.readFileSync(path.join(installed, file))
    if (file === manifest) {
      const actual = JSON.parse(after)
      assert.deepEqual(actual.bin, meta.bin)
      assert.equal(actual.version, version)
      assert(!actual.scripts && !actual.private && !actual.dependencies)
    } else {
      assert.equal(digest(after), digest(contents), 'Unexpected file content: ' + file)
    }
  }
  assert.equal(execFileSync(tool, ['--version'], options).trim(), version)
  process.stdout.write(execFileSync(tool, ['verify'], options))
  assert(!fs.existsSync(path.join(work, '.local')), 'verify must not install the bridge')
  const sha = digest(fs.readFileSync(archive)) + '  ' + name + '\n'
  fs.writeFileSync(archive + '.sha256', sha, { flag: 'wx', mode: 0o600 })
  for (const suffix of ['', '.sha256']) {
    fs.renameSync(archive + suffix, path.join(dist, name + suffix))
  }
  process.stdout.write(sha)
} finally {
  fs.rmSync(work, { recursive: true, force: true })
}
