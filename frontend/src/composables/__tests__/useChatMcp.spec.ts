import { beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, reactive } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { useChatMcp } from '../useChatMcp'
import type { ExternalMcpServer } from '@/api/chatMcp'

// useChatMcp.spec.ts verifies ownership of external service credentials during
// account replacement and component cleanup. Deferred local discoveries expose
// late completion ordering, while fixtures keep all external requests unbilled
// and avoid writing credentials into persistent browser storage.

// Account and discovery fixtures retain the same reactive boundaries as the page.
const api = vi.hoisted(() => ({ catalog: vi.fn(), discover: vi.fn() }))
const auth = reactive({ user: { id: 1 } })
const server: ExternalMcpServer = {
  id: 'github',
  name: 'GitHub',
  endpoint: 'https://api.githubcopilot.com/mcp/readonly',
  docs_url: 'https://github.com/github/github-mcp-server',
  auth: 'required',
  allowed_tools: ['get_file_contents'],
}
vi.mock('@/stores', () => ({ useAuthStore: () => auth }))
vi.mock('@/api/chatMcp', () => ({ readMcpServers: api.catalog, discoverMcpTools: api.discover }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

// workspace mounts the connection controller with its genuine Vue lifetime hooks.
function workspace() {
  let mcp!: ReturnType<typeof useChatMcp>
  const view = mount(
    defineComponent({
      setup() {
        mcp = useChatMcp()
        return () => null
      },
    }),
  )
  return {
    view,
    get mcp() {
      return mcp
    },
  }
}

beforeEach(() => {
  vi.resetAllMocks()
  auth.user = { id: 1 }
  api.catalog.mockResolvedValue([server])
})

describe('workspace MCP account isolation', () => {
  // A token is connected for one account and then that account is replaced.
  // Both the enabled connection and any unsubmitted token draft clear synchronously.
  it('clears connection credentials immediately after account replacement', async () => {
    api.discover.mockResolvedValue([
      { name: 'get_file_contents', description: 'Read file', input_schema: { type: 'object' } },
    ])
    const mounted = workspace()
    mounted.mcp.credentials.value.github = 'account-one-token'
    await mounted.mcp.connect(server)
    expect(mounted.mcp.snapshot()[0].accessToken).toBe('account-one-token')
    expect(mounted.mcp.credentials.value.github).toBe('')
    auth.user = { id: 2 }
    expect(mounted.mcp.snapshot()).toEqual([])
    expect(mounted.mcp.credentials.value).toEqual({})
    mounted.view.unmount()
  })

  // Account replacement happens while a remote discovery promise remains unresolved.
  // Its signal is aborted and late tools cannot become another account's enabled connection.
  it('discards a late discovery from the previous account', async () => {
    let finish!: (tools: unknown[]) => void
    api.discover.mockImplementation(
      () =>
        new Promise((resolve) => {
          finish = resolve
        }),
    )
    const mounted = workspace()
    mounted.mcp.credentials.value.github = 'old-token'
    const pending = mounted.mcp.connect(server)
    const signal = api.discover.mock.calls[0][2] as AbortSignal
    auth.user = { id: 2 }
    expect(signal.aborted).toBe(true)
    finish([
      { name: 'get_file_contents', description: 'Read file', input_schema: { type: 'object' } },
    ])
    await pending
    await flushPromises()
    expect(mounted.mcp.snapshot()).toEqual([])
    expect(mounted.mcp.connecting.value).toBe('')
    mounted.view.unmount()
  })

  // The user leaves the page with an unfinished credential draft and pending catalog read.
  // Cleanup cancels owned network work and removes both drafts and connected credentials.
  it('aborts catalog loading and clears drafts on unmount', async () => {
    api.catalog.mockImplementation(() => new Promise(() => {}))
    const mounted = workspace()
    mounted.mcp.credentials.value.github = 'draft-token'
    void mounted.mcp.loadCatalog()
    const signal = api.catalog.mock.calls[0][0] as AbortSignal
    mounted.view.unmount()
    expect(signal.aborted).toBe(true)
    expect(mounted.mcp.credentials.value).toEqual({})
  })

  // Opening the catalog marks the current account loaded until an account switch resets it.
  // Replacement accounts must clear catalogLoaded so an already open panel fetches its own catalog.
  it('tracks catalogLoaded per account scope and resets it on account change', async () => {
    const mounted = workspace()
    expect(mounted.mcp.catalogLoaded.value).toBe(false)
    await mounted.mcp.loadCatalog()
    expect(mounted.mcp.catalogLoaded.value).toBe(true)
    auth.user = { id: 2 }
    expect(mounted.mcp.catalogLoaded.value).toBe(false)
    expect(mounted.mcp.catalog.value).toEqual([])
    mounted.view.unmount()
  })
})
