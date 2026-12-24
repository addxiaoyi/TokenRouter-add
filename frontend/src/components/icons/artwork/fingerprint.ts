import { createFallbackIcon } from '../createFallbackIcon'

// fingerprint.ts draws the fingerprint inspection link in the shared icon viewport.
// Open ridges and staggered endpoints keep the inner loops separate at sidebar size.
// The shared wrapper supplies the stroke and theme color.

export default createFallbackIcon('fingerprint', [
  ['path', { d: 'M4.5 5.5a10 10 0 0 1 16.8 4' }],
  ['path', { d: 'M2.5 14.5V12a9.5 9.5 0 0 1 .6-3.3' }],
  ['path', { d: 'M5 18c.7-1.6 1-3.6 1-6a6 6 0 0 1 12 0c0 2.9-.4 5.6-1.2 8' }],
  ['path', { d: 'M8 20.5c1-2.4 1.5-5.3 1.5-8.5a2.5 2.5 0 0 1 5 0v1' }],
  ['path', { d: 'M14.2 16.5c-.3 2-.7 3.6-1.3 5.5M21.5 13l-.5 4' }],
])
