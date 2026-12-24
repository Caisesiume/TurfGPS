'use strict'
const { test } = require('node:test')
const assert = require('node:assert/strict')
const { spawnSync } = require('node:child_process')
const path = require('node:path')
const { selected, risk, head } = require('./snapshot.cjs')
const { lookup, validate } = require('./lookup.cjs')

test('selection excludes private, generated and out-of-scope paths', () => {
  for (const file of ['.env', 'service/internal/../main.go', 'service/internal/testdata/api.go',
    'web/src/auth.ts', 'web/src/local.generated.ts', 'migrations/demo.sql', 'service/cmd/CON.go',
    'service/internal/secret/x.go', 'tools/knowledge/lookup.cjs']) assert.equal(selected(file, true), false, file)
  for (const file of ['service/internal/planner/planner.go', 'web/src/App.tsx']) assert.ok(selected(file, true))
  assert.equal(selected('../README.md', false), false)
  assert.ok(risk.test('password = "example"'))
  assert.ok(risk.test('postgresql://example'))
})

test('look up a requirement, read it by line and locate an Owner decision', () => {
  const result = lookup('turf_docs', { query: 'FR-126', limit: 1 })
  const [, file, line] = result.match(/(docs\/Requirements\/safety-exclusions.md):(\d+)/)
  assert.match(lookup('turf_docs', { file, line: Number(line) }), /## FR-126/)
  assert.match(lookup('turf_docs', { query: 'RD-068', limit: 1 }), /DECISIONS.md:\d+ +RD-068/)
  assert.ok(result.includes(head().slice(0, 12)))
  assert.ok(lookup('turf_docs', { query: 'journey', limit: 25 }).length <= 4000)
})

test('old instructions require historical search', () => {
  const args = { query: 'agent organization', limit: 25 }
  assert.doesNotMatch(lookup('turf_docs', args), /docs\/archive\/|agent-org-directive/)
  assert.match(lookup('turf_docs', { ...args, history: true }), /Historical reference only\.\n[^\n]+\.md:/)
})

test('reject path traversal, invalid selectors, oversized and write requests', () => {
  for (const args of [{ file: '../.env', line: 1 }, { file: 'docs/../README.md', line: 1 },
    { file: 'README.md', line: 0 }, { query: 'x'.repeat(200) }, { query: 'x', limit: 26 },
    { query: 'x', history: 'true' }]) assert.throws(() => validate('turf_docs', args))
  assert.throws(() => lookup('turf_docs', { file: 'service/go.mod', line: 1 }))
  assert.throws(() => lookup('turf_code', { action: 'refresh', query: 'a' }))
})

test('stdio exposes exactly two bounded read-only tools', () => {
  const messages = [
    { id: 1, method: 'initialize', params: { protocolVersion: '2025-06-18' } },
    { method: 'notifications/initialized' },
    { id: 2, method: 'tools/list' },
    { id: 3, method: 'tools/call', params: { name: 'turf_docs', arguments: { query: 'FR-126' } } },
    { id: 4, method: 'tools/call', params: { name: 'shell', arguments: {} } }
  ]
  const r = spawnSync(process.execPath, [path.join(__dirname, 'lookup.cjs'), 'serve'], {
    input: messages.map(m => JSON.stringify({ jsonrpc: '2.0', ...m })).join('\n') + '\n', encoding: 'utf8'
  })
  assert.equal(r.status, 0, r.stderr)
  const replies = r.stdout.trim().split('\n').map(l => JSON.parse(l))
  assert.deepEqual(replies.map(r => r.id), [1, 2, 3, 4])
  assert.equal(replies[0].result.protocolVersion, '2025-06-18')
  const { tools } = replies[1].result
  assert.deepEqual(tools.map(t => t.name), ['turf_docs', 'turf_code'])
  assert.ok(tools.every(t => t.annotations.readOnlyHint))
  assert.match(replies[2].result.content[0].text, /FR-126/)
  assert.ok(replies[3].result.isError)
})

test('SpannerCG resolves Go callers and TypeScript definitions', () => {
  const callers = lookup('turf_code', { action: 'callers', query: 'checkedLeg' })
  assert.match(callers, /PlanLeg .*service\/internal\/planner\/planner\.go:/)
  assert.match(lookup('turf_code', { action: 'search', query: 'App' }), /web\/src\/App\.tsx/)
})
