// directFingerprint.ts sends independent fingerprint prompts to a user-selected
// API endpoint. It supports complete JSON replies from three explicit protocols.
// Request failures, refusals, tools, and output truncation produce operational
// errors so a transport problem cannot become a model identity verdict.
//
// Credentials travel only to the validated destination selected in the form.
// Redirects, cookies, referrers, and application API interceptors are excluded.
// Each invocation makes one request with its own deadline, follows the caller's
// cancellation signal, and has no retry or proxy fallback. Sampling parameters
// remain protocol defaults to avoid silently changing model behavior.

// FingerprintProtocol names the explicitly selected request and response wire format.
export type FingerprintProtocol = 'chat' | 'responses' | 'messages'

// DirectFingerprintConfig holds temporary form values for one explicitly authorized sampling run.
export interface DirectFingerprintConfig {
  baseURL: string // User-selected API destination.
  apiKey: string // In-memory authorization secret.
  model: string // Literal requested model.
  protocol: FingerprintProtocol // Selected wire format.
}

// ApiReply limits inspected fields to complete text and protocol completion metadata.
interface ApiReply {
  choices?: {
    finish_reason?: string | null
    message?: { content?: unknown; refusal?: unknown; tool_calls?: unknown[] }
  }[] // Chat completion choices.
  status?: string // Responses completion status.
  output?: { type?: string; content?: { type?: string; text?: string }[] }[] // Responses output blocks.
  stop_reason?: string // Messages termination reason.
  content?: { type?: string; text?: string }[] // Messages content blocks.
  error?: unknown // Protocol error payload.
}

// FingerprintRequestError preserves transport context while exposing only a safe display code.
class FingerprintRequestError extends Error {
  readonly cause: unknown // Original transport exception.

  // constructor associates a safe operational code with its original diagnostic cause.
  constructor(code: string, cause: unknown) {
    super(code)
    this.cause = cause
  }
}

// fingerprintEndpoint resolves a base or full endpoint without changing its host.
// HTTPS is required outside loopback. Credentials, queries, and fragments are
// rejected before any request so secrets cannot be embedded into a navigable URL.
export function fingerprintEndpoint(baseURL: string, protocol: FingerprintProtocol): string {
  let url: URL
  try {
    url = new URL(baseURL.trim())
  } catch {
    throw new Error('invalidEndpoint')
  }
  const loopback = ['localhost', '127.0.0.1', '[::1]'].includes(url.hostname)
  if (
    (url.protocol !== 'https:' && !(loopback && url.protocol === 'http:')) ||
    url.username ||
    url.password ||
    url.search ||
    url.hash
  ) {
    throw new Error('invalidEndpoint')
  }
  const suffix = { chat: '/chat/completions', responses: '/responses', messages: '/messages' }[
    protocol
  ]
  let path = url.pathname.replace(/\/+$/, '')
  const endpointPattern = /\/(?:chat\/completions|responses|messages)$/
  if (endpointPattern.test(path)) path = path.replace(endpointPattern, suffix)
  else path = `${path || '/v1'}${suffix}`
  url.pathname = path
  return url.href
}

// fingerprintText extracts completed text for the explicitly selected protocol.
// Truncated, refused, tool-only, and malformed replies throw a sample error;
// callers retain earlier samples and let the user retry a complete run.
export function fingerprintText(reply: ApiReply, protocol: FingerprintProtocol): string {
  if (!reply || typeof reply !== 'object' || reply.error) throw new Error('invalidReply')
  let text = ''
  if (protocol === 'chat') {
    const choice = reply.choices?.[0]
    if (
      choice?.finish_reason !== 'stop' ||
      choice.message?.refusal ||
      choice.message?.tool_calls?.length
    )
      throw new Error('incompleteReply')
    if (typeof choice.message?.content === 'string') text = choice.message.content
  } else if (protocol === 'responses') {
    if (reply.status !== 'completed' || !Array.isArray(reply.output))
      throw new Error('incompleteReply')
    // Hidden tool calls would change how integer samples are generated, so they invalidate the direct-language-model sampling contract.
    if (
      reply.output.some((block) => !['message', 'reasoning'].includes(block.type ?? '')) ||
      reply.output.some((block) => block.content?.some((part) => part.type === 'refusal'))
    )
      throw new Error('incompleteReply')
    text = reply.output
      .filter((block) => block.type === 'message')
      .flatMap((block) => block.content ?? [])
      .filter((part) => part.type === 'output_text')
      .map((part) => part.text ?? '')
      .join('\n')
  } else {
    if (
      !['end_turn', 'stop_sequence'].includes(reply.stop_reason ?? '') ||
      !Array.isArray(reply.content)
    )
      throw new Error('incompleteReply')
    if (reply.content.some((part) => part.type === 'tool_use')) throw new Error('incompleteReply')
    text = reply.content
      .filter((part) => part.type === 'text')
      .map((part) => part.text ?? '')
      .join('\n')
  }
  if (!text.trim() || text.length > 24_000) throw new Error('invalidReply')
  return text
}

// requestFingerprintSample sends one paid upstream prompt and returns its complete text.
// The caller supplies consent and cancellation for the run. Each request has a
// ninety-second deadline and a requested output budget of 4096 tokens; upstream
// pricing and reasoning-token accounting remain the endpoint operator's rules.
export async function requestFingerprintSample(
  config: DirectFingerprintConfig,
  prompt: string,
  signal: AbortSignal,
): Promise<string> {
  const endpoint = fingerprintEndpoint(config.baseURL, config.protocol)
  if (!config.apiKey.trim() || !config.model.trim()) throw new Error('missingConfig')
  const controller = new AbortController()
  // The child deadline must also follow page cancellation, including a signal aborted before admission to this request.
  const cancel = () => controller.abort()
  signal.addEventListener('abort', cancel, { once: true })
  if (signal.aborted) controller.abort()
  const timeout = setTimeout(cancel, 90_000)
  const headers: Record<string, string> = { 'Content-Type': 'application/json' }
  let body: Record<string, unknown>
  if (config.protocol === 'messages') {
    headers['x-api-key'] = config.apiKey.trim()
    headers['anthropic-version'] = '2023-06-01'
    headers['anthropic-dangerous-direct-browser-access'] = 'true'
    body = {
      model: config.model.trim(),
      messages: [{ role: 'user', content: prompt }],
      max_tokens: 4096,
      stream: false,
    }
  } else {
    headers.Authorization = `Bearer ${config.apiKey.trim()}`
    body =
      config.protocol === 'responses'
        ? {
            model: config.model.trim(),
            input: prompt,
            max_output_tokens: 4096,
            stream: false,
            store: false,
          }
        : {
            model: config.model.trim(),
            messages: [{ role: 'user', content: prompt }],
            max_completion_tokens: 4096,
            stream: false,
          }
  }
  try {
    const response = await fetch(endpoint, {
      method: 'POST',
      headers,
      body: JSON.stringify(body),
      signal: controller.signal,
      credentials: 'omit',
      redirect: 'error',
      referrerPolicy: 'no-referrer',
    })
    // Provider response bodies can echo credentials or internal details; expose only the HTTP status in page errors.
    if (!response.ok) throw new Error(`http:${response.status}`)
    return fingerprintText(await response.json(), config.protocol)
  } catch (error) {
    if (signal.aborted) throw new DOMException('Cancelled', 'AbortError')
    if (controller.signal.aborted) throw new FingerprintRequestError('requestTimeout', error)
    if (error instanceof TypeError) throw new FingerprintRequestError('networkFailed', error)
    if (error instanceof SyntaxError) throw new FingerprintRequestError('invalidReply', error)
    throw error
  } finally {
    clearTimeout(timeout)
    signal.removeEventListener('abort', cancel)
  }
}
