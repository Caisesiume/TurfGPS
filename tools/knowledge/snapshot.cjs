'use strict'

const fs = require('node:fs')
const path = require('node:path')
const { spawnSync } = require('node:child_process')
const { createHash } = require('node:crypto')
const root = path.resolve(__dirname, '../..')
const windows = process.platform === 'win32'
const clean = {}
for (const key of ['SystemRoot', 'WINDIR', 'SystemDrive', 'COMSPEC', 'OS']) {
  if (process.env[key]) clean[key] = process.env[key]
}

function git(args, input) {
  const { status, stdout } = spawnSync('git', ['--no-lazy-fetch', '--no-replace-objects', ...args], {
    cwd: root, input, windowsHide: true, maxBuffer: 64 << 20,
    env: { ...clean, PATH: process.env.PATH, HOME: process.env.HOME,
      USERPROFILE: process.env.USERPROFILE, GIT_TERMINAL_PROMPT: '0' }
  })
  if (status !== 0) throw Error('Cannot read local Git objects. Check repository ownership and Git version.')
  return stdout
}

function head() {
  const rev = git(['rev-parse', '--verify', 'HEAD^{commit}']).toString().trim()
  if (!/^[a-f0-9]{40,64}$/.test(rev)) throw Error('Invalid HEAD')
  return rev
}

// No checkout, filters, symlinks, submodules, untracked data or environment files.
function selected(name, code) {
  if (!/^[\w./-]+$/.test(name) || name.split('/').some(p => !p || p.startsWith('.') ||
    p.endsWith('.') || /^(con|nul|prn|aux|com\d|lpt\d)(\.|$)/i.test(p))) return false
  if (!code) return /^(README|docs\/.+)\.md$/.test(name)
  return /^(service\/(cmd|internal)\/.+\.go|web\/src\/.+\.tsx?)$/.test(name) &&
    !/secret|credential|auth|token|keypair|passwd|password|session|vault|fixture|testdata|mockdata|vendor\/|node_modules\/|generated|\.gen\.|\.local\./i.test(name)
}

const risk = /-----BEGIN [\w ]*PRIVATE KEY|(?:postgres(?:ql)?|mysql|redis|amqps?):\/\/|https?:\/\/[^/\s:]+:[^/\s@]+@|(?:gh[pousr]_|github_pat_|sk-(?:proj-)?)[\w-]{15,}|\b(?:AKIA|ASIA)[A-Z0-9]{16}|eyJ[\w-]{12,}\.[\w-]{10,}|(?:password|passphrase|api.?key|access.?token|secret|private.?key|bearer|auth.?token)\s*[:=]+\s*["'\x60][^"'\x60\s]{4,}|["'\x60][A-Za-z0-9+/_=-]{40,}["'\x60]|DATABASE_URL/i

function blobs(commit, code) {
  const entries = git(['ls-tree', '-r', '-l', '-z', commit, '--', ...(code ? ['service', 'web/src'] : ['docs', 'README.md'])])
  const files = []
  for (const row of entries.toString().split('\0')) {
    const m = /^100(?:644|755) blob ([a-f0-9]+) +(\d+)\t(.+)$/.exec(row)
    if (m && +m[2] <= 1048576 && selected(m[3], code)) files.push([m[3], m[1]])
  }
  return files
}

function read(files) {
  const raw = git(['cat-file', '--batch'], files.map(([, id]) => id + '\n').join(''))
  const result = new Map()
  let offset = 0
  for (const [name, id] of files) {
    const start = raw.indexOf(10, offset) + 1
    const [oid, type, size] = raw.toString('ascii', offset, start - 1).split(' ')
    if (oid !== id || type !== 'blob' || !/^\d+$/.test(size)) throw Error('Unexpected Git object')
    offset = start + Number(size) + 1
    const body = raw.toString('utf8', start, offset - 1)
    if (body && !body.includes('\0')) result.set(name, body)
  }
  return result
}

function parser(cwd, request) {
  const build = !request
  const writable = build ? cwd : path.join(cwd, '.spannercg')
  const env = { ...clean, DO_NOT_TRACK: '1', SPANNERCG_NO_UPDATE_CHECK: '1', SPANNERCG_NO_DAEMON: '1',
    SPANNERCG_NO_STORE_WORKER: '1', SPANNERCG_PARSE_WORKERS: '2', SPANNERCG_NO_WAL_DEFER: '1' }
  for (const k of ['HOME', 'TEMP', 'TMP', 'APPDATA', 'LOCALAPPDATA', 'USERPROFILE', 'XDG_CONFIG_HOME']) env[k] = writable
  const pinned = path.join(__dirname, 'node_modules', windows ? 'node-win-x64/bin/node.exe' : 'node-linux-x64/bin/node')
  const node = fs.existsSync(pinned) ? pinned : process.execPath
  const result = spawnSync(node, ['--permission', '--no-warnings', '--allow-fs-read=' + __dirname,
    '--allow-fs-read=' + cwd, '--allow-fs-write=' + writable, ...(build ? ['--allow-worker'] : []),
    path.join(__dirname, 'graph.cjs'), build ? 'build' : 'query'], {
    cwd, env, windowsHide: true, timeout: build ? 120000 : 15000, encoding: 'utf8',
    input: build ? '' : JSON.stringify(request)
  })
  if (result.status !== 0) throw Error('SpannerCG failed. Check tools/knowledge installation and Node 26.15.1. ' +
    (result.error?.code || result.stderr.slice(-300)))
  return JSON.parse(result.stdout.trim().split('\n').at(-1))
}

function graph(commit, request) {
  const files = blobs(commit, true)
  const moduleName = 'module github.com/Caisesiume/TurfGPS/service'
  if (git(['show', commit + ':service/go.mod']).toString().split(/\r?\n/)[0] !== moduleName)
    throw Error('Go module changed. Check path mapping.')
  const digest = createHash('sha256').update(JSON.stringify(files))
  for (const f of [__filename, path.join(__dirname, 'graph.cjs'), path.join(__dirname, 'package-lock.json')])
    digest.update(fs.readFileSync(f))
  const cache = path.join(root, '.turfgps-index')
  const dest = path.join(cache, digest.digest('hex'))
  const metadata = path.join(dest, 'summary.json')
  fs.mkdirSync(cache, { recursive: true, mode: 0o700 })
  if (fs.lstatSync(cache).isSymbolicLink()) throw Error('Unsafe cache directory')
  if (!fs.existsSync(metadata)) {
    const temp = fs.mkdtempSync(path.join(cache, 'build-'))
    try {
      const work = path.join(temp, 'source')
      fs.mkdirSync(work)
      fs.writeFileSync(path.join(work, 'go.mod'), moduleName + '\n')
      let copied = 0
      for (const [name, body] of read(files)) {
        if (risk.test(body)) continue
        const file = path.join(work, name.replace(/^service\//, ''))
        fs.mkdirSync(path.dirname(file), { recursive: true })
        fs.writeFileSync(file, body, { flag: 'wx' })
        copied++
      }
      const result = parser(work)
      const publish = path.join(temp, 'publish')
      fs.mkdirSync(publish)
      fs.renameSync(path.join(work, '.spannercg'), path.join(publish, '.spannercg'))
      fs.writeFileSync(path.join(publish, 'summary.json'), JSON.stringify({ ...result, copied }))
      try { fs.renameSync(publish, dest) } catch (e) { if (!fs.existsSync(metadata)) throw e }
    } finally { fs.rmSync(temp, { recursive: true, force: true }) }
  }
  if (fs.lstatSync(dest).isSymbolicLink() || fs.lstatSync(path.join(dest, '.spannercg')).isSymbolicLink())
    throw Error('Unsafe index')
  return request ? parser(dest, request) : fs.readFileSync(metadata, 'utf8')
}

module.exports = { head, graph, read, blobs, selected, risk }
