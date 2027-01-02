import { expect, test } from 'vitest'
import { readFileSync } from 'node:fs'

test('landscape review panels leave at least half the width for the map at enlarged text sizes', () => {
  // jsdom has no layout engine. Guard the track definition that left just
  // 24px at 568px wide with a 32px root, including private overrides.
  const sheet = new CSSStyleSheet()
  sheet.replaceSync(readFileSync('src/index.css', 'utf8'))
  const grids = Array.from(sheet.cssRules)
    .filter((rule): rule is CSSMediaRule => rule instanceof CSSMediaRule && rule.conditionText.includes('landscape'))
    .flatMap(rule => Array.from(rule.cssRules))
    .filter((rule): rule is CSSStyleRule => rule instanceof CSSStyleRule &&
      ['.route-review', '.private-route'].includes(rule.selectorText) && rule.style.display === 'grid')

  expect(grids.some(rule => rule.selectorText === '.route-review')).toBe(true)
  for (const rule of grids) {
    expect(rule.style.gridTemplateColumns).toBe('minmax(0, 1fr) min(50%, 24rem)')
  }
})
