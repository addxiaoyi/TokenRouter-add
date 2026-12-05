import { onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAuthStore } from '@/stores'
import {
  discoverMcpTools,
  readMcpServers,
  type ExternalMcpServer,
  type McpConnection,
} from '@/api/chatMcp'

// useChatMcp.ts owns explicit external service connections for one mounted chat
// workspace. Credentials remain in memory and are removed with account changes
// or unmount. Connecting a service discovers its reading tools before those
// tools can be advertised to the model.
//
// Requests share an account generation with their published state. A late
// catalog or discovery response cannot install a previous account's connection.
// Every pending request is cancelled before clearing state, and callers take a
// snapshot for each chat run so later UI actions cannot change that run's
// authorization or credential midway through a tool sequence.

// useChatMcp exposes account-scoped discovery, credentials, and connected tool snapshots.
// Invoke during component setup. The composable clears credentials on unmount
// and account replacement; callers disable connection edits during chat generation.
export function useChatMcp() {
  const auth = useAuthStore()
  const { t } = useI18n()
  // Connection drafts and requests belong only to the currently mounted account.
  const catalog = ref<ExternalMcpServer[]>([])
  const catalogLoaded = ref(false)
  const connections = ref<McpConnection[]>([])
  const credentials = ref<Record<string, string>>({})
  const loading = ref(false)
  const connecting = ref('')
  const error = ref('')
  const activeCall = ref('')
  let generation = 0
  let discovery: AbortController | undefined
  let catalogRequest: AbortController | undefined

  // loadCatalog reads available services without sending credentials to external hosts.
  // Account generation checks discard late responses. Explicit refresh retains
  // existing connections and reports availability errors alongside their state.
  async function loadCatalog() {
    const current = generation
    catalogRequest?.abort()
    const controller = new AbortController()
    catalogRequest = controller
    loading.value = true
    error.value = ''
    try {
      const servers = await readMcpServers(controller.signal)
      if (current === generation && catalogRequest === controller) {
        catalog.value = servers
        catalogLoaded.value = true
      }
    } catch {
      if (current === generation && !controller.signal.aborted)
        error.value = t('chat.mcp.loadFailed')
    } finally {
      if (current === generation && catalogRequest === controller) loading.value = false
    }
  }

  // connect discovers one selected service before making its tools model-visible.
  // Only one discovery runs at a time. Failed or empty discovery keeps the
  // service disconnected and presents an explicit retryable configuration error.
  async function connect(server: ExternalMcpServer) {
    if (connecting.value) return
    const current = generation
    const accessToken = credentials.value[server.id]?.trim() ?? ''
    const controller = new AbortController()
    discovery = controller
    connecting.value = server.id
    error.value = ''
    try {
      const tools = await discoverMcpTools(server.id, accessToken, controller.signal)
      if (current !== generation || controller.signal.aborted) return
      if (!tools.length) throw new Error('No approved reading tools were returned')
      connections.value = [
        ...connections.value.filter((connection) => connection.server.id !== server.id),
        { server, tools, accessToken },
      ]
      credentials.value[server.id] = ''
    } catch {
      if (current === generation && !controller.signal.aborted)
        error.value = t('chat.mcp.connectFailed', { name: server.name })
    } finally {
      if (current === generation) {
        connecting.value = ''
        discovery = undefined
      }
    }
  }

  // disconnect removes a service and its session credential from subsequent chat runs.
  function disconnect(id: string) {
    connections.value = connections.value.filter((connection) => connection.server.id !== id)
    delete credentials.value[id]
  }

  // snapshot captures enabled tools and credentials for a single authorized chat run.
  function snapshot(): McpConnection[] {
    return connections.value.map((connection) => ({ ...connection, tools: [...connection.tools] }))
  }

  // reset invalidates pending discovery before discarding account-owned connection secrets.
  function reset() {
    generation++
    discovery?.abort()
    catalogRequest?.abort()
    catalog.value = []
    catalogLoaded.value = false
    connections.value = []
    credentials.value = {}
    connecting.value = ''
    activeCall.value = ''
    error.value = ''
    loading.value = false
  }

  watch(
    () => auth.user?.id,
    () => {
      // Invalidate pending results before another account loads the same service
      // identifiers; a matching service name does not establish credential ownership.
      reset()
    },
    { immediate: true, flush: 'sync' },
  )
  onBeforeUnmount(reset)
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
  }
}
