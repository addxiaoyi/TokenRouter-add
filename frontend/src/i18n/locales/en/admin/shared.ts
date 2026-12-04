import modelAttributes from './modelAttributes'
import overview from './overview'
import pricing from './pricing'
import resources from './resources'

// shared.ts collects the English administrator namespaces referenced by shared
// charts, badges, and marketplace views. Loading these fragments inside the core
// catalog keeps user and public routes translated without downloading settings,
// provider, or operations administration dictionaries.

export default {
  profit: { title: 'Profit records' },
  mcp: { title: 'MCP Management' },
  plugins: { title: 'Plugin Management' },
  ...modelAttributes,
  ...overview,
  ...pricing,
  ...resources,
}
