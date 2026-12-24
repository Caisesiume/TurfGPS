'use strict'

// Keep the package and its parsers behind Node's permission boundary.
const fs = require('node:fs')
const path = require('node:path')
const pkg = '@google-cloud/spannercg'
if (process.versions.node !== '26.15.1') throw Error('Expected pinned Node 26.15.1')
if (!process.permission || ['net', 'child', 'addons'].some(k => process.permission.has(k))) {
  throw Error('Use the isolated lookup launcher with Node 26.15.1')
}
if (require(pkg + '/package.json').version !== '0.1.19') throw Error('Unexpected SpannerCG API')
const { CodeGraph } = require(pkg)
const { ToolHandler } = require(pkg + '/dist/mcp/tools')

async function run() {
  const root = process.cwd()
  const build = process.argv[2] === 'build'
  const graph = build ? await CodeGraph.init(root) : await CodeGraph.openForQueries(root)
  try {
    if (graph.isAttached()) throw Error('Expected local SQLite')
    if (build) {
      const { success, filesIndexed, filesErrored, nodesCreated, edgesCreated } = await graph.indexAll()
      if (!success || filesErrored || !nodesCreated || !edgesCreated) throw Error('Incomplete code graph')
      return { filesIndexed, nodesCreated, edgesCreated }
    }
    const { action, query, file, limit } = JSON.parse(fs.readFileSync(0, 'utf8'))
    if (!['search', 'callers', 'callees', 'impact'].includes(action)) throw Error('Unsupported query')
    const args = action === 'search' ? { query } : { symbol: query }
    if (file) args.file = file.replace(/^service\//, '')
    args.limit = limit
    const result = await new ToolHandler(graph).execute('spannercg_' + action, args)
    if (result.isError) throw Error('Query failed')
    return result.content.map(c => c.text).join('\n')
      .replace(/(^|[^\w./-])((?:internal|cmd)\/[\w./-]+\.go)\b/g, '$1service/$2')
      .replaceAll(root + path.sep, '')
  } finally {
    graph.close()
  }
}

run().then(value => console.log(JSON.stringify(value))).catch(error => {
  console.error(error.message)
  process.exitCode = 1
})
