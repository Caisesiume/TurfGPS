'use strict'

const { head, graph, blobs, read } = require('./snapshot.cjs')
const actions = ['search', 'callers', 'callees', 'impact']
const query = { type: 'string', minLength: 1, maxLength: 180 }
const file = { type: 'string', maxLength: 220 }
const limit = { type: 'integer', minimum: 1, maximum: 25 }
const tool = (name, description, properties, required) => ({
  name, description, annotations: { readOnlyHint: true },
  inputSchema: { type: 'object', properties, required, additionalProperties: false }
})
const tools = [
  tool('turf_docs', 'Find project definitions or IDs. Use file + line for an excerpt. History is inactive reference material.',
    { query, file, line: { type: 'integer', minimum: 1 }, limit, history: { type: 'boolean' } }, []),
  tool('turf_code', 'Filtered SpannerCG on committed Go and TypeScript. Verify call sites against source.',
    { action: { type: 'string', enum: actions }, query, file, limit }, ['action', 'query'])
]

function validate(name, args) {
  const schema = tools.find(t => t.name === name)?.inputSchema
  if (!schema || !args || typeof args !== 'object' || Array.isArray(args)) throw Error('Invalid request')
  for (const k of schema.required) if (!Object.hasOwn(args, k)) throw Error('Missing ' + k)
  for (const [k, v] of Object.entries(args)) {
    if (!Object.hasOwn(schema.properties, k)) throw Error('Unsupported argument')
    const p = schema.properties[k]
    if (p.type === 'integer' ? !Number.isSafeInteger(v) || v < 1 || v > (p.maximum || 1000000)
      : typeof v !== p.type || (p.type === 'string' && (!v.trim() || v.length > p.maxLength || /[\x00-\x1f]/.test(v))))
      throw Error('Invalid ' + k)
    if (p.enum && !p.enum.includes(v)) throw Error('Unknown action')
  }
  if (args.file && (!/^[\w./-]+$/.test(args.file) || args.file.includes('..') || args.file.startsWith('/')))
    throw Error('Use a repository-relative file')
}

const historical = /^(docs\/(archive\/|HANDOFF\.md|adr\/(agent-org-|ADR-000[1235]-)))/
let library
function documents(commit, { query, file, line, limit = 6, history = false }) {
  if (!library || library.commit !== commit) {
    const files = read(blobs(commit, false))
    for (const [name, text] of files) files.set(name, text.split(/\r?\n/))
    library = { commit, files }
  }
  if (line) {
    if (query || !file) throw Error('Use file + line only')
    const lines = library.files.get(file)
    if (!lines || line > lines.length) throw Error('Unknown file or line')
    const label = historical.test(file) ? 'Historical reference only. ' : ''
    return label + file + '\n' + lines.slice(line - 1, line + 22).map((s, i) => (line + i) + ' ' + s).join('\n')
  }
  if (!query) throw Error('Provide search terms or a file and line')
  const terms = query.toLowerCase().trim().split(/\s+/)
  const hits = []
  for (const [path, lines] of library.files) {
    if ((file && file !== path) || historical.test(path) !== history) continue
    let title = '', start = 1, best
    for (let i = 0; i < lines.length; i++) {
      const row = lines[i].trim()
      if (/^#{1,6}\s/.test(row)) {
        if (best) hits.push(best)
        best = undefined
        title = row.replace(/^#+\s+/, '')
        start = i + 1
      }
      if (!row) continue
      const heading = title.toLowerCase()
      const text = row.toLowerCase()
      const match = s => terms.every(t => s.includes(t))
      const context = path.toLowerCase() + ' ' + heading + ' ' + text
      if (!match(context)) continue
      const score = (match(heading) ? 20 : 0) + (match(text) ? 5 : 0) +
        (start === i + 1 ? 3 : 0) + (heading.startsWith(terms[0]) ? 12 : 0) -
        (/\/(INDEX|TRACEABILITY|README)\.md$/.test(path) ? 2 : 0)
      if (!best || score > best.score) best = { score, path, title, start, line: i + 1, row }
    }
    if (best) hits.push(best)
  }
  const matches = hits.sort((a, b) => b.score - a.score).slice(0, limit)
  return (history ? 'Historical reference only.\n' : '') + (matches.map(h =>
    h.path + ':' + h.line + '  ' + h.title.slice(0, 130) +
    (h.line === h.start ? '' : ' — ' + h.row.slice(0, 160))).join('\n') || 'No matches. Try fewer words or git grep.')
}

function lookup(name, args) {
  validate(name, args)
  const commit = head()
  const body = name === 'turf_docs' ? documents(commit, args) : graph(commit, { limit: 10, ...args })
  return 'Committed HEAD ' + commit.slice(0, 12) + ' · verify local changes\n' +
    (body.length > 3800 ? body.slice(0, 3800) + '\n[truncated]' : body)
}

// One stdio server, no listener or background indexer. Re-read HEAD on each call.
function serve() {
  const lines = require('node:readline').createInterface({ input: process.stdin, crlfDelay: Infinity })
  lines.on('line', line => {
    let id = null
    const reply = response => process.stdout.write(JSON.stringify({ jsonrpc: '2.0', id, ...response }) + '\n')
    let request
    try { request = JSON.parse(line) } catch { return reply({ error: { code: -32700, message: 'Parse error' } }) }
    if (request?.id == null) return
    id = request.id
    const { method, params } = request
    try {
      if (method === 'initialize') {
        const versions = ['2025-11-25', '2025-06-18', '2025-03-26', '2024-11-05']
        return reply({ result: { protocolVersion: versions.includes(params?.protocolVersion) ? params.protocolVersion : versions[0],
          capabilities: { tools: {} }, serverInfo: { name: 'turfgps', version: '1' } } })
      }
      if (method === 'ping') return reply({ result: {} })
      if (method === 'tools/list') return reply({ result: { tools } })
      if (method !== 'tools/call') return reply({ error: { code: -32601, message: 'Unknown method' } })
      reply({ result: { content: [{ type: 'text', text: lookup(params?.name, params?.arguments) }] } })
    } catch (e) {
      reply({ result: { isError: true, content: [{ type: 'text', text: e.message.slice(0, 400) }] } })
    }
  })
}

function main([action, ...rest]) {
  if (action === 'serve') return serve()
  if (action === 'index') return console.log(graph(head()))
  if (action === 'read') return console.log(lookup('turf_docs', { file: rest[0], line: Number(rest[1]) }))
  if (action === 'docs' || action === 'history')
    return console.log(lookup('turf_docs', { query: rest.join(' '), history: action === 'history' }))
  if (actions.includes(action))
    return console.log(lookup('turf_code', { action, query: rest[0], ...(rest[1] && { file: rest[1] }) }))
  throw Error('Expected docs|history WORDS, read FILE LINE, search|callers|callees|impact SYMBOL [FILE], index or serve')
}

if (require.main === module) {
  try { main(process.argv.slice(2)) } catch (e) { console.error(e.message); process.exitCode = 1 }
}
module.exports = { lookup, validate }
