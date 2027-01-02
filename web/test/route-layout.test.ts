import { expect, test } from 'vitest'
import { readFileSync } from 'node:fs'

const sheet = new CSSStyleSheet()
sheet.replaceSync(readFileSync('src/index.css', 'utf8'))

test('landscape review panels leave at least half the width for the map at enlarged text sizes', () => {
  // jsdom has no layout engine. Guard the track definition that left just
  // 24px at 568px wide with a 32px root, including private overrides.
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

test('narrow reviews size actions from their words and scroll the label with them', () => {
  // At a 32px root both the 360px portrait and 284px landscape panels
  // need the override, including while a button has keyboard focus.
  const narrow = Array.from(sheet.cssRules).find((rule): rule is CSSContainerRule =>
    rule instanceof CSSContainerRule && rule.conditionText === '(width <= 16rem)')
  const rules = Array.from(narrow!.cssRules).filter((rule): rule is CSSStyleRule => rule instanceof CSSStyleRule)
  const style = (selector: string) => rules.find(rule => rule.selectorText === selector)?.style
  expect(style('.zone-actions')?.position).toBe('static')
  expect(style('.zone-actions')?.flexWrap).toBe('wrap')
  expect(style('.zone-actions > span')?.display).toBe('block')
  expect(style('.zone-actions > button')?.flexBasis).toBe('min-content')
})
