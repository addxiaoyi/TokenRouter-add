import { describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import ChatMcpPanel from '../ChatMcpPanel.vue'
import chat from '@/i18n/locales/en/chat'
import type { ExternalMcpServer, McpConnection } from '@/api/chatMcp'
import type { useChatMcp } from '@/composables/useChatMcp'

// ChatMcpPanel.spec.ts exercises disclosure loading, error and empty separation,
// and external link sanitization on the chat workspace MCP configuration panel.
// A local controller double isolates catalog transitions from network requests so
// deep links, account resets, and unsafe URLs can be verified deterministically.

// createController builds a reactive controller double matching useChatMcp's interface.
function createController(overrides?: Partial<ReturnType<typeof useChatMcp>>) {
  const catalog = ref<ExternalMcpServer[]>([])
  const catalogLoaded = ref(false)
  const connections = ref<McpConnection[]>([])
  const credentials = ref<Record<string, string>>({})
  const loading = ref(false)
  const connecting = ref('')
  const error = ref('')
  const activeCall = ref('')
  const loadCatalog = vi.fn().mockResolvedValue(undefined)
  const connect = vi.fn().mockResolvedValue(undefined)
  const disconnect = vi.fn()
  const snapshot = vi.fn(() => [])
  return {
    catalog,
    catalogLoaded,
    connections,
    credentials,
    loading,
    connecting,
    error,
    activeCall,
    loadCatalog,
    connect,
    disconnect,
    snapshot,
    ...overrides,
  } as ReturnType<typeof useChatMcp>
}

// mountPanel mounts ChatMcpPanel with real English translations and stubbed icon transitions.
function mountPanel(mcp: ReturnType<typeof useChatMcp>, expanded = false) {
  return mount(ChatMcpPanel, {
    props: { mcp, disabled: false, expanded },
    global: {
      plugins: [
        createI18n({
          legacy: false,
          locale: 'en',
          messages: {
            en: {
              chat,
              common: { loading: 'Loading', refresh: 'Refresh' },
            },
          },
        }),
      ],
      stubs: { Icon: true },
    },
  })
}

describe('ChatMcpPanel', () => {
  // Deep linking to /chat?tools=1 mounts the disclosure already expanded and must load immediately.
  // An account switch that clears catalogLoaded while expanded must trigger a fresh catalog read.
  it('loads the catalog on initial expanded mount and reloads after an account reset', async () => {
    const mcp = createController()
    const wrapper = mountPanel(mcp, true)
    await flushPromises()
    expect(mcp.loadCatalog).toHaveBeenCalledTimes(1)
    expect(wrapper.get('button[aria-expanded]').attributes('aria-expanded')).toBe('true')
    mcp.catalogLoaded.value = true
    await flushPromises()
    mcp.catalogLoaded.value = false
    await flushPromises()
    expect(mcp.loadCatalog).toHaveBeenCalledTimes(2)
    wrapper.unmount()
  })

  // A failed catalog read leaves the list empty while presenting an explicit error message.
  // The panel must hide the empty-catalog notice during errors and label the action Retry until loaded.
  it('separates error and empty states and switches the footer button to Refresh once loaded', async () => {
    const mcp = createController()
    mcp.error.value = chat.mcp.loadFailed
    const wrapper = mountPanel(mcp, true)
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toBe(chat.mcp.loadFailed)
    expect(wrapper.text()).not.toContain(chat.mcp.empty)
    expect(wrapper.findAll('button').at(-1)!.text()).toBe(chat.retry)

    mcp.error.value = ''
    mcp.catalogLoaded.value = true
    mcp.catalog.value = [
      {
        id: 'github',
        name: 'GitHub',
        endpoint: 'https://api.githubcopilot.com/mcp/readonly',
        docs_url: 'javascript:alert(1)',
        auth: 'required',
        allowed_tools: ['get_file_contents'],
      },
    ]
    await flushPromises()
    expect(wrapper.find('a').exists()).toBe(false)
    expect(wrapper.findAll('button').at(-1)!.text()).toBe('Refresh')
    wrapper.unmount()
  })
})
