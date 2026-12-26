// SPECIFICATION, Attribute rarity. Only a starting point for an opted-in player.
export const attributes: ReadonlyMap<number, string> = new Map([
  [23, 'Summit'], [22, 'National Park'], [14, 'Castle/Fort'], [3, 'Water Zone'],
  [6, 'Winner Zone'], [16, 'Ruins/Ancient Remains'], [21, 'Monument'],
  [15, 'World Heritage'], [13, 'Train Station'], [8, 'Bridge'], [9, 'Holy'],
])

export function completeOrder(order: readonly number[]) {
  return Array.isArray(order) && order.length === attributes.size &&
    new Set(order).size === attributes.size && Array.from(order).every(id => attributes.has(id))
}
