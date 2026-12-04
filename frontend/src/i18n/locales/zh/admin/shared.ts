import modelAttributes from './modelAttributes'
import overview from './overview'
import pricing from './pricing'
import resources from './resources'

// shared.ts collects the Simplified Chinese administrator namespaces referenced
// by shared charts, badges, and marketplace views. Loading these fragments inside
// the core catalog keeps user and public routes translated without downloading
// settings, provider, or operations administration dictionaries.

export default {
  profit: { title: '利润统计' },
  mcp: { title: 'MCP 管理' },
  plugins: { title: '插件管理' },
  ...modelAttributes,
  ...overview,
  ...pricing,
  ...resources,
}
