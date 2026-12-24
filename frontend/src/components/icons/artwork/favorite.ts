import { createFallbackIcon } from '../createFallbackIcon'

// favorite.ts supplies the five-point outline used to pin sidebar entries.
// The editor fills the outline for saved favorites, keeping this action distinct
// from the orbital stars symbol used for account balances.
export default createFallbackIcon('favorite', [
  ['path', { d: 'M12 2.5 15 8.6l6.8 1-4.9 4.8 1.15 6.8L12 18l-6.05 3.2 1.15-6.8-4.9-4.8 6.8-1Z' }],
])
