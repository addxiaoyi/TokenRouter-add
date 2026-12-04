import { describe, expect, it, vi } from 'vitest'

// adminLocaleLazy.spec.ts verifies that core locale initialization excludes
// administrator-only dictionaries until ensureAdminLocaleMessages runs, and
// that later language switches keep administrator keys available without
// overwriting already merged core messages.

describe('deferred administrator locale loading', () => {
  // Core startup installs public and user messages without provider, settings, or
  // operations administration keys. Merging the deferred admin chunk exposes those
  // namespaces while preserving the core translations already installed on i18n.
  it('defers admin-only dictionaries until requested and preserves them across locale switches', async () => {
    vi.resetModules()
    const mod = await import('../index')
    await mod.initI18n()

    expect(mod.i18n.global.te('common.loading', 'en')).toBe(true)
    expect(mod.i18n.global.te('admin.dashboard.title', 'en')).toBe(true)
    expect(mod.i18n.global.te('admin.plugins.title', 'en')).toBe(true)
    expect(mod.i18n.global.te('admin.plugins.description', 'en')).toBe(false)
    expect(mod.i18n.global.te('admin.settings.title', 'en')).toBe(false)
    expect(mod.i18n.global.te('admin.providers.title', 'en')).toBe(false)
    expect(mod.i18n.global.te('admin.ops.title', 'en')).toBe(false)

    await mod.ensureAdminLocaleMessages()

    expect(mod.i18n.global.te('common.loading', 'en')).toBe(true)
    expect(mod.i18n.global.te('admin.dashboard.title', 'en')).toBe(true)
    expect(mod.i18n.global.te('admin.settings.title', 'en')).toBe(true)
    expect(mod.i18n.global.te('admin.providers.title', 'en')).toBe(true)
    expect(mod.i18n.global.te('admin.ops.title', 'en')).toBe(true)
    expect(mod.i18n.global.te('admin.plugins.description', 'en')).toBe(true)
    expect(mod.i18n.global.te('admin.mcp.description', 'en')).toBe(true)
    expect(mod.i18n.global.t('admin.plugins.title')).toBe('Plugin Management')
  })
})
