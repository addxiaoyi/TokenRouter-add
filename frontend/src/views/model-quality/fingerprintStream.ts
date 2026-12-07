import type {
  FingerprintProtocol,
  FingerprintReply,
  FingerprintSampleProgress,
} from './directFingerprint'

// fingerprintStream.ts assembles fingerprint samples from the three supported SSE
// protocols while publishing received text for inspection. A visible fragment is
// provisional: the caller admits a sample only after its protocol supplies a
// successful termination and the complete reply passes normal text validation.
// Reasoning and keepalive events never enter the integer sample or output pane.
//
// Decoder state spans byte boundaries, and event state spans network reads.
// Text blocks retain their protocol order rather than mixing interleaved parts.
// Reader cleanup covers completion, cancellation and parse failure; none of these
// paths retries the paid request or promotes a broken stream into a verdict.

// Stream buffers bound displayed samples and individual event envelopes independently of network chunk size.
export const MAX_SAMPLE_CHARACTERS = 24_000
const MAX_EVENT_CHARACTERS = 256_000

// FingerprintEvent describes the protocol fields needed to assemble and validate streamed samples.
interface FingerprintEvent {
  type?: string // Native protocol event name.
  error?: unknown // Safe failure detection only.
  choices?: {
    index?: number // Chat candidate position.
    delta?: {
      content?: string // Incremental visible text.
      refusal?: unknown // Rejected sample indication.
      tool_calls?: unknown[] // Tool execution invalidates sampling.
    }
    finish_reason?: string | null // Chat termination marker.
  }[]
  response?: FingerprintReply // Final Responses API snapshot.
  delta?: { type?: string; text?: string; stop_reason?: string } | string // Protocol text or termination delta.
  index?: number // Messages block position.
  output_index?: number // Responses output item position.
  content_index?: number // Responses content block position.
  content_block?: { type?: string; text?: string } // Initial Messages content block.
  item?: { type?: string } // Responses output item metadata.
  part?: { type?: string } // Responses content part metadata.
}

// readFingerprintStream returns one terminated protocol reply and publishes provisional text.
// The caller supplies the fetch cancellation signal and validates the returned
// reply before analysis. Missing termination, malformed frames and non-text work
// reject the sample even when earlier fragments have already reached the page.
//
// Chat requires a stop reason before DONE or EOF; Messages requires message_stop
// after an accepted stop reason. Responses uses its completed snapshot as the
// authoritative reply, so final output is never appended to deltas a second time.
export async function readFingerprintStream(
  response: Response,
  protocol: FingerprintProtocol,
  signal: AbortSignal,
  publish?: (progress: FingerprintSampleProgress) => void,
): Promise<FingerprintReply> {
  if (!response.body) throw new Error('invalidReply')
  const reader = response.body.getReader()
  const decoder = new TextDecoder()
  const blocks = new Map<number, string>()
  const responseParts = new Map<number, Map<number, string>>()
  let pending = ''
  let text = ''
  let stopReason: string | undefined

  // append publishes only visible text while keeping protocol block boundaries intact.
  // Responses items have independent content indexes; Messages uses one block
  // index. Rebuilding in index order preserves the same separators as JSON replies.
  function append(fragment: string, block = 0, item = 0) {
    if (protocol === 'responses') {
      const parts = responseParts.get(item) ?? new Map<number, string>()
      parts.set(block, (parts.get(block) ?? '') + fragment)
      responseParts.set(item, parts)
      text = [...responseParts.entries()]
        .sort(([left], [right]) => left - right)
        .flatMap(([, parts]) =>
          [...parts.entries()].sort(([left], [right]) => left - right).map(([, part]) => part),
        )
        .join('\n')
    } else {
      blocks.set(block, (blocks.get(block) ?? '') + fragment)
      text = [...blocks.entries()]
        .sort(([left], [right]) => left - right)
        .map(([, part]) => part)
        .join(protocol === 'messages' ? '\n' : '')
    }
    if (text.length > MAX_SAMPLE_CHARACTERS) throw new Error('invalidReply')
    if (fragment) publish?.({ phase: 'streaming', text })
  }

  // consume validates a complete SSE event before advancing its protocol state.
  // Metadata and keepalives leave output untouched. Rejected or truncated model
  // work raises a safe code without displaying the provider's diagnostic payload.
  function consume(frame: string): FingerprintReply | undefined {
    const lines = frame.split(/\r?\n/)
    const payload = lines
      .filter((line) => line.startsWith('data:'))
      .map((line) => line.slice(5).replace(/^ /, ''))
      .join('\n')
    if (!payload) return
    if (payload === '[DONE]') {
      if (protocol !== 'chat' || stopReason !== 'stop') throw new Error('incompleteReply')
      return { choices: [{ finish_reason: stopReason, message: { content: text } }] }
    }
    const event = JSON.parse(payload) as FingerprintEvent
    if (!event || typeof event !== 'object' || event.error) throw new Error('invalidReply')
    const kind =
      event.type ??
      lines
        .find((line) => line.startsWith('event:'))
        ?.slice(6)
        .trim()
    if (kind === 'error' || kind === 'response.failed') throw new Error('invalidReply')
    if (protocol === 'chat') {
      const choice = event.choices?.find((entry) => entry.index == null || entry.index === 0)
      if (choice?.delta?.refusal || choice?.delta?.tool_calls?.length)
        throw new Error('incompleteReply')
      if (typeof choice?.delta?.content === 'string') append(choice.delta.content)
      if (choice?.finish_reason) {
        if (choice.finish_reason !== 'stop') throw new Error('incompleteReply')
        stopReason = choice.finish_reason
      }
    } else if (protocol === 'responses') {
      if (
        kind === 'response.incomplete' ||
        kind === 'response.refusal.delta' ||
        (kind === 'response.output_item.added' &&
          !['message', 'reasoning'].includes(event.item?.type ?? '')) ||
        (kind === 'response.content_part.added' && event.part?.type === 'refusal')
      )
        throw new Error('incompleteReply')
      if (kind === 'response.output_text.delta' && typeof event.delta === 'string')
        append(event.delta, event.content_index ?? 0, event.output_index ?? 0)
      if (kind === 'response.completed') {
        if (!event.response) throw new Error('invalidReply')
        return event.response
      }
    } else {
      const delta = typeof event.delta === 'object' ? event.delta : undefined
      if (kind === 'content_block_start') {
        const block = event.content_block
        if (!['text', 'thinking', 'redacted_thinking'].includes(block?.type ?? ''))
          throw new Error('incompleteReply')
        if (block?.type === 'text') append(block.text ?? '', event.index ?? 0)
      }
      if (kind === 'content_block_delta' && delta?.type === 'text_delta')
        append(delta.text ?? '', event.index ?? 0)
      if (kind === 'message_delta' && delta?.stop_reason) {
        if (!['end_turn', 'stop_sequence'].includes(delta.stop_reason))
          throw new Error('incompleteReply')
        stopReason = delta.stop_reason
      }
      if (kind === 'message_stop') {
        if (!stopReason) throw new Error('incompleteReply')
        return { stop_reason: stopReason, content: [{ type: 'text', text }] }
      }
    }
  }

  try {
    while (true) {
      if (signal.aborted) throw new DOMException('Cancelled', 'AbortError')
      const chunk = await reader.read()
      if (signal.aborted) throw new DOMException('Cancelled', 'AbortError')
      pending += decoder.decode(chunk.value, { stream: !chunk.done })
      let boundary = /\r?\n\r?\n/.exec(pending)
      while (boundary) {
        if (boundary.index > MAX_EVENT_CHARACTERS) throw new Error('invalidReply')
        const frame = pending.slice(0, boundary.index)
        pending = pending.slice(boundary.index + boundary[0].length)
        const reply = consume(frame)
        if (reply) return reply
        boundary = /\r?\n\r?\n/.exec(pending)
      }
      if (pending.length > MAX_EVENT_CHARACTERS) throw new Error('invalidReply')
      if (chunk.done) break
    }
    if (pending.trim()) throw new Error('incompleteReply')
    if (protocol === 'chat' && stopReason === 'stop')
      return { choices: [{ finish_reason: stopReason, message: { content: text } }] }
    throw new Error('incompleteReply')
  } finally {
    // Release the stream on every exit so a cancelled or rejected sample cannot
    // leave browser response processing attached to a later detector run.
    try {
      await reader.cancel()
    } finally {
      reader.releaseLock()
    }
  }
}
