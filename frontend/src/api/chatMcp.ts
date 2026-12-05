import { apiClient } from './client'
import { streamChat, type ChatDelta, type ChatTool, type ChatWireMessage } from './chat'

// chatMcp.ts discovers approved external tools and continues model turns with
// their results. Service credentials travel only to authenticated panel routes;
// the model receives function schemas and result text, while the selected
// gateway key retains its existing model permissions and billing behavior.
//
// One invocation captures its enabled tools and credentials before the first
// model request. Call identifiers are echoed with their matching tool results,
// including parallel calls emitted in one turn. Continuations share cancellation
// and preserve emitted text. A failed network request stops the run instead of
// automatically replaying a potentially billable model or external request.

// ExternalMcpServer describes a pinned official service available to this workspace.
export interface ExternalMcpServer {
  id: string // Stable catalog service identifier.
  name: string // Official service display name.
  endpoint: string // Pinned remote MCP address.
  docs_url: string // Official configuration documentation address.
  auth: 'none' | 'optional' | 'required' // Service credential requirement.
  allowed_tools: string[] // Server-side permitted upstream tool names.
}

// ExternalMcpTool carries the upstream name and schema returned during discovery.
export interface ExternalMcpTool {
  name: string // Original upstream tool lookup name.
  description: string // Model-visible operation description.
  input_schema: Record<string, unknown> // JSON object argument schema.
}

// McpConnection holds an explicitly connected service for this mounted workspace.
export interface McpConnection {
  server: ExternalMcpServer // Selected fixed catalog entry.
  tools: ExternalMcpTool[] // Successfully discovered reading tools.
  accessToken: string // In-memory credential excluded from model messages and history.
}

// ExternalMcpReply describes model-visible text and the remote tool's completion status.
interface ExternalMcpReply {
  content: string // Textual external tool output.
  is_error: boolean // Remote MCP tool failure flag.
  truncated: boolean // Server excerpt limit was reached.
}

// Tool limits cap per-run external work and gateway schema count independently.
const MAX_TOOL_ROUNDS = 4
const MAX_ENABLED_TOOLS = 64

// readMcpServers retrieves the catalog without attempting any external connection.
export async function readMcpServers(signal: AbortSignal): Promise<ExternalMcpServer[]> {
  const { data } = await apiClient.get<ExternalMcpServer[]>('/user/chat/mcp/servers', { signal })
  return data
}

// discoverMcpTools connects one service using the requesting user's ephemeral token.
// The caller owns cancellation and keeps the token outside persistent history.
// Authentication and availability errors remain explicit for a manual retry.
export async function discoverMcpTools(
  server: string,
  accessToken: string,
  signal: AbortSignal,
): Promise<ExternalMcpTool[]> {
  const { data } = await apiClient.post<ExternalMcpTool[]>(
    `/user/chat/mcp/servers/${encodeURIComponent(server)}/tools`,
    { access_token: accessToken },
    { signal, timeout: 60000 },
  )
  return data
}

// streamMcpChat runs bounded model continuations using only captured reading tools.
// The caller owns the abort signal and must discard callbacks from a previous
// account. Protocol messages are temporary; only emitted text enters history.
// A final turn without tools closes the loop after the external-round limit.
//
// Each assistant call receives exactly one matching tool reply before another
// model turn is sent. Invalid arguments fail the run before tool execution.
// Remote failure flags and truncation remain visible to the model so it can
// qualify its answer instead of treating an incomplete excerpt as full evidence.
export async function streamMcpChat(
  key: string,
  model: string,
  messages: ChatWireMessage[],
  connections: McpConnection[],
  signal: AbortSignal,
  emit: (delta: ChatDelta) => void,
  progress: (label: string) => void,
): Promise<void> {
  const bindings = new Map<string, { connection: McpConnection; tool: ExternalMcpTool }>()
  const definitions: ChatTool[] = []
  for (const connection of connections) {
    for (const tool of connection.tools) {
      const name = `mcp_${connection.server.id}_${tool.name}`
      if (name.length > 64 || !/^[a-zA-Z0-9_-]+$/.test(name))
        throw new Error('External tool name is not gateway compatible')
      bindings.set(name, { connection, tool })
      definitions.push({
        type: 'function',
        function: { name, description: tool.description, parameters: tool.input_schema },
      })
    }
  }
  if (definitions.length > MAX_ENABLED_TOOLS) throw new Error('Too many connected MCP tools')
  const wire = [...messages]
  let totalTokens = 0
  try {
    for (let round = 0; round <= MAX_TOOL_ROUNDS; round++) {
      signal.throwIfAborted()
      let turnTokens = 0
      const turn = await streamChat(
        key,
        model,
        wire,
        signal,
        (delta) => {
          if (delta.tokens != null) turnTokens = delta.tokens
          emit({ ...delta, ...(delta.tokens != null ? { tokens: totalTokens + turnTokens } : {}) })
        },
        round < MAX_TOOL_ROUNDS ? definitions : [],
      )
      totalTokens += turnTokens
      if (!turn.toolCalls.length) return
      if (round === MAX_TOOL_ROUNDS) throw new Error('MCP tool round limit reached')
      // Validate the entire call batch first; a malformed later argument must not
      // leave earlier tools executed while the model receives no matching reply.
      // Empty argument strings map to an empty object for parameterless MCP tools.
      const calls = turn.toolCalls.map((call) => {
        const binding = bindings.get(call.function.name)
        if (!binding) throw new Error('The model selected an unconnected MCP tool')
        const rawArguments = call.function.arguments.trim()
        const args: unknown = rawArguments ? JSON.parse(rawArguments) : {}
        if (!args || typeof args !== 'object' || Array.isArray(args))
          throw new Error('MCP arguments must be an object')
        return { call, binding, args }
      })
      wire.push({
        role: 'assistant',
        content: turn.content || null,
        tool_calls: turn.toolCalls,
        ...(turn.reasoning ? { reasoning_content: turn.reasoning } : {}),
      })
      for (const { call, binding, args } of calls) {
        signal.throwIfAborted()
        progress(`${binding.connection.server.name} · ${binding.tool.name}`)
        const { data } = await apiClient.post<ExternalMcpReply>(
          `/user/chat/mcp/servers/${encodeURIComponent(binding.connection.server.id)}/call`,
          {
            access_token: binding.connection.accessToken,
            name: binding.tool.name,
            arguments: args,
          },
          { signal, timeout: 60000 },
        )
        wire.push({ role: 'tool', tool_call_id: call.id, content: JSON.stringify(data) })
      }
      progress('')
      if (turn.content) emit({ content: '\n\n', reasoning: '' })
    }
  } finally {
    // Clearing only this invocation's progress lets the workspace reject stale
    // updates using the same account generation as its streamed response text.
    progress('')
  }
}
