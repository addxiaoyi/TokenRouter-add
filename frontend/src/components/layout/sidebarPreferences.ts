import type { NavItem } from './navigationItems'

// sidebarPreferences.ts arranges the destinations available in a workspace.
// Paths identify preferences across locale changes and plugin reloads. The
// navigation catalog supplies each label, icon, permission and nested menu.

// SidebarSection contains the links rendered under one translated heading.
export interface SidebarSection {
  key: string // Sidebar translation key.
  items: NavItem[] // Available top-level destinations.
}

// SidebarPreferences describes the saved layout for one account and workspace.
export interface SidebarPreferences {
  favorites: string[] // Pinned paths in display order.
  hidden: string[] // Paths omitted during navigation.
  order: Record<string, string[]> // Destination order within each section.
}

// defaultSidebar returns a fresh layout that follows the live catalog order.
export function defaultSidebar(): SidebarPreferences {
  return { favorites: [], hidden: [], order: {} }
}

// arrangeSidebar moves favorites out of their original sections and preserves
// catalog order for new entries. The editor includes hidden links so users can
// restore them, while the sidebar passes a predicate to retain active routes.
export function arrangeSidebar(
  sections: SidebarSection[],
  preferences: SidebarPreferences,
  keepHidden: (item: NavItem) => boolean,
): SidebarSection[] {
  const { favorites, hidden, order } = preferences
  const pinned: NavItem[] = []
  const arranged: SidebarSection[] = []
  for (const section of sections) {
    const items: NavItem[] = []
    for (const item of section.items) {
      if (hidden.includes(item.path) && !keepHidden(item)) continue
      if (favorites.includes(item.path)) pinned.push(item)
      else items.push(item)
    }
    if (!items.length) continue
    const paths = order[section.key]
    if (paths) {
      const rank = new Map(paths.map((path, index) => [path, index]))
      items.sort((a, b) => (rank.get(a.path) ?? paths.length) - (rank.get(b.path) ?? paths.length))
    }
    arranged.push({ key: section.key, items })
  }
  if (pinned.length) {
    pinned.sort((a, b) => favorites.indexOf(a.path) - favorites.indexOf(b.path))
    arranged.unshift({ key: 'favorites', items: pinned })
  }
  return arranged
}
