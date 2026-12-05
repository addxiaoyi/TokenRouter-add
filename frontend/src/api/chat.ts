import { buildGatewayUrl } from './url'

// chat.ts sends playground requests through the same authenticated gateway as
// external clients. Keys remain in caller memory and never enter conversation
// persistence. Model discovery observes the selected key's routing restrictions.
// Streaming keeps incomplete UTF-8 and SSE frames until their boundaries arrive.
//
// A terminal marker or finish reason distinguishes completion from a broken
// connection. Cancellation closes the response reader, and bounded buffering
// rejects oversized events before they can consume unlimited browser memory.
// Partial text stays with the caller when later protocol or network work fails.

// ChatMessage carries conversation text and optional local reasoning display.
export interface ChatMessage {
  role: 'user' | 'assistant' | 'system' // Gateway conversation role.
  content: string // Visible conversation text.
  reasoning?: string // Optional model reasoning text.
}

// ChatDelta exposes response fragments without upstream provider diagnostics.
export interface ChatDelta {
  content: string // Incremental visible output.
  reasoning: string // Incremental reasoning output.
  tokens?: number // Total reported token count.
}

// ChatToolCall preserves one model-selected function and its assembled JSON arguments.
export interface ChatToolCall {
  id: string // Provider-issued tool call identifier.
  type: 'function' // Supported gateway tool call kind.
  function: {
    name: string // Selected namespaced function name.
    arguments: string // Complete JSON object argument string.
  }
}

// ChatTool describes a function offered to the model during this request.
export interface ChatTool {
  type: 'function' // Gateway function tool kind.
  function: {
    name: string // Stable namespaced gateway function name.
    description: string // Model-visible external tool purpose.
    parameters: Record<string, unknown> // JSON object parameter schema.
  }
}

// ChatWireMessage carries transient tool protocol state outside persisted text history.
export interface ChatWireMessage {
  role: ChatMessage['role'] | 'tool' // Gateway message protocol role.
  content: string | null // Message text or null tool-call content.
  reasoning?: string // Local metadata excluded from transmission.
  reasoning_content?: string // Current turn reasoning required by some tool protocols.
  tool_calls?: ChatToolCall[] // Assistant-selected pending tool operations.
  tool_call_id?: string // Tool reply's matching assistant call identifier.
}

// ChatTurn returns assembled protocol output after a complete streamed model turn.
export interface ChatTurn {
  content: string // Complete visible response for this turn.
  reasoning: string // Complete model reasoning for tool continuation.
  toolCalls: ChatToolCall[] // Indexed fragments joined into complete calls.
}

// Stream limits bound one event and the complete visible response independently.
const MAX_EVENT_BYTES = 1024 * 1024
const MAX_RESPONSE_CHARACTERS = 1024 * 1024
const MAX_TOOL_CALLS = 16

// readChatModels obtains model identifiers permitted by the selected API key.
// The caller owns cancellation and must discard results after changing keys.
// Failed discovery is reported instead of offering an unrelated catalog.
export async function readChatModels(key: string, signal: AbortSignal): Promise<string[]> {
  const response = await fetch(buildGatewayUrl('/v1/models'), {
    headers: { Authorization: `Bearer ${key}` },
    signal,
    credentials: 'omit',
  })
  if (!response.ok) throw new Error(`Model discovery failed (${response.status})`)
  const body = (await response.json()) as { data?: { id: string }[] }
  if (!Array.isArray(body.data)) throw new Error('Invalid model discovery response')
  return [
    ...new Set(
      body.data.map((item) => item.id).filter((id) => typeof id === 'string' && id.length > 0),
    ),
  ].sort()
}

// streamChat emits text from a billed gateway chat request until completion.
// The caller supplies an active key, a permitted model, and a cancellation
// signal. Wire messages exclude local reasoning and UI metadata. Partial output
// is emitted immediately; failures after output still reject the promise so the
// caller can mark that response incomplete without retrying a charged request.
// Decoder state survives split byte sequences, and SSE fields are interpreted
// only after the whole event arrives, including CRLF-delimited provider streams.
export async function streamChat(
  key: string,
  model: string,
  messages: ChatWireMessage[],
  signal: AbortSignal,
  emit: (delta: ChatDelta) => void,
  tools: ChatTool[] = [],
): Promise<ChatTurn> {
  const response = await fetch(buildGatewayUrl('/v1/chat/completions'), {
    method: 'POST',
    credentials: 'omit',
    signal,
    headers: { Authorization: `Bearer ${key}`, 'Content-Type': 'application/json' },
    body: JSON.stringify({
      model,
      messages: messages.map(({ role, content, tool_calls, tool_call_id, reasoning_content }) => ({
        role,
        content,
        ...(tool_calls ? { tool_calls } : {}),
        ...(tool_call_id ? { tool_call_id } : {}),
        ...(reasoning_content ? { reasoning_content } : {}),
      })),
      ...(tools.length ? { tools } : {}),
      stream: true,
      stream_options: { include_usage: true },
    }),
  })
  if (!response.ok) throw new Error(`Chat request failed (${response.status})`)
  if (!response.body) throw new Error('Chat response stream is missing')
  const reader = response.body.getReader()
  const decoder = new TextDecoder()
  let pending = ''
  let completed = false
  let characters = 0
  const turn: ChatTurn = { content: '', reasoning: '', toolCalls: [] }
  const calls = new Map<number, ChatToolCall>()
  try {
    while (true) {
      const chunk = await reader.read()
      pending += decoder.decode(chunk.value, { stream: !chunk.done })
      if (pending.length > MAX_EVENT_BYTES) throw new Error('Chat event exceeds the size limit')
      let boundary = /\r?\n\r?\n/.exec(pending)
      while (boundary) {
        const event = pending.slice(0, boundary.index)
        pending = pending.slice(boundary.index + boundary[0].length)
        const payload = event
          .split(/\r?\n/)
          .filter((line) => line.startsWith('data:'))
          .map((line) => line.slice(5).trimStart())
          .join('\n')
        if (payload === '[DONE]') {
          completed = true
          return completeChatTurn(turn, calls)
        }
        if (payload) {
          const value = JSON.parse(payload) as {
            error?: unknown
            choices?: {
              delta?: {
                content?: string
                reasoning_content?: string
                tool_calls?: {
                  index: number
                  id?: string
                  type?: string
                  function?: { name?: string; arguments?: string }
                }[]
              }
              finish_reason?: string | null
            }[]
            usage?: { total_tokens?: number }
          }
          if (value.error) throw new Error('The model could not complete the response')
          const choice = value.choices?.[0]
          const content = typeof choice?.delta?.content === 'string' ? choice.delta.content : ''
          const reasoning =
            typeof choice?.delta?.reasoning_content === 'string'
              ? choice.delta.reasoning_content
              : ''
          characters += content.length + reasoning.length
          turn.content += content
          turn.reasoning += reasoning
          // Providers interleave calls by index and split JSON across events. Keep
          // each call separate until completion so arguments cannot reach another tool.
          for (const fragment of choice?.delta?.tool_calls ?? []) {
            if (
              !Number.isInteger(fragment.index) ||
              fragment.index < 0 ||
              fragment.index >= MAX_TOOL_CALLS
            )
              throw new Error('Invalid chat tool call index')
            if (fragment.type && fragment.type !== 'function')
              throw new Error('Unsupported chat tool call type')
            const call = calls.get(fragment.index) ?? {
              id: '',
              type: 'function' as const,
              function: { name: '', arguments: '' },
            }
            call.id += fragment.id ?? ''
            call.function.name += fragment.function?.name ?? ''
            call.function.arguments += fragment.function?.arguments ?? ''
            characters +=
              (fragment.id?.length ?? 0) +
              (fragment.function?.name?.length ?? 0) +
              (fragment.function?.arguments?.length ?? 0)
            calls.set(fragment.index, call)
          }
          if (characters > MAX_RESPONSE_CHARACTERS)
            throw new Error('Chat response exceeds the size limit')
          if (choice?.finish_reason === 'length' || choice?.finish_reason === 'content_filter')
            throw new Error('Chat response was truncated')
          if (choice?.finish_reason) completed = true
          emit({ content, reasoning, tokens: value.usage?.total_tokens })
        }
        boundary = /\r?\n\r?\n/.exec(pending)
      }
      if (chunk.done) break
    }
    if (!completed || pending.trim()) throw new Error('Chat stream ended before completion')
    return completeChatTurn(turn, calls)
  } finally {
    // Closing the reader also stops provider output after a terminal marker or
    // parser failure; callers retain fragments already emitted before this cleanup.
    try {
      await reader.cancel()
    } finally {
      reader.releaseLock()
    }
  }
}

// completeChatTurn checks call identities before publishing assembled protocol output.
// Missing names or duplicate identifiers reject the response before execution.
// Arguments remain strings until the workspace validates each selected operation.
function completeChatTurn(turn: ChatTurn, calls: Map<number, ChatToolCall>): ChatTurn {
  const identifiers = new Set<string>()
  turn.toolCalls = [...calls.entries()]
    .sort(([left], [right]) => left - right)
    .map(([, call]) => {
      if (!call.id || !call.function.name || identifiers.has(call.id))
        throw new Error('Incomplete chat tool call')
      identifiers.add(call.id)
      return call
    })
  return turn
}
