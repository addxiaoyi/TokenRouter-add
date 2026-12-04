import core from './core'
import admin from './admin'

// index.ts exports the complete Simplified Chinese interface catalog by combining
// the core user catalog with the full administrator namespace. Tests and parity
// checks consume this entry point while runtime loading splits core and admin chunks.

export default {
  ...core,
  admin,
}
