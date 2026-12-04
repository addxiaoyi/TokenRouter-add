import shared from './shared'
import lazy from './lazy'

// index.ts combines the shared and administrator-only Simplified Chinese catalogs
// into the complete admin namespace. Tests and full-catalog parity checks import
// this module directly, while runtime code loads shared messages first and merges
// lazy messages only for administrator sessions.

export default {
  ...shared,
  ...lazy,
}
