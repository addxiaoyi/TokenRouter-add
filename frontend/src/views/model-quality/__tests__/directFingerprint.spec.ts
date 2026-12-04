import { afterEach, describe, expect, it, vi } from 'vitest'
import {
  fingerprintEndpoint,
  fingerprintText,
  requestFingerprintSample,
} from '../directFingerprint'

// directFingerprint.spec.ts exercises destination handling and completed-text
// admission without contacting any model service. Mocked requests verify where
// credentials travel, which protocol fields are sent, and how incomplete replies
// remain operational failures instead of model identity classifications.

// Fixtures use a placeholder credential exclusively inside the mocked fetch boundary and release all browser substitutions after each case.
const config = {
  baseURL: 'https://example.com/v1',
  apiKey: 'sample-only-key',
  model: 'sample-model',
  protocol: 'chat' as const,
}
afterEach(() => {
  vi.unstubAllGlobals()
  vi.useRealTimers()
})

describe('fingerprint destination and response contracts', () => {
  // A user may provide either a root, prefixed base, or full protocol endpoint.
  // Resolution preserves the selected host and avoids appending duplicate protocol paths.
  it.each([
    ['https://example.com', 'chat', 'https://example.com/v1/chat/completions'],
    ['https://example.com/custom/v1/', 'responses', 'https://example.com/custom/v1/responses'],
    ['https://example.com/v1/chat/completions', 'messages', 'https://example.com/v1/messages'],
    ['http://127.0.0.1:8080/v1', 'messages', 'http://127.0.0.1:8080/v1/messages'],
  ] as const)('resolves endpoint case %#', (base, protocol, expected) => {
    expect(fingerprintEndpoint(base, protocol)).toBe(expected)
  })

  // Navigable secrets and insecure remote destinations fail before fetch can run.
  // This protects the same endpoint contract for manual and programmatic submission.
  it.each([
    'http://example.com',
    'https://user:secret@example.com',
    'https://example.com?key=secret',
    'https://example.com/#secret',
    'javascript:alert(1)',
  ])('rejects unsuitable destination case %#', (base) => {
    expect(() => fingerprintEndpoint(base, 'chat')).toThrow('invalidEndpoint')
  })

  // Each supported protocol exposes a different completion marker and text location.
  // Only complete textual outputs pass through to the statistical analysis stage.
  it('extracts complete text from all three protocols', () => {
    expect(
      fingerprintText(
        { choices: [{ finish_reason: 'stop', message: { content: '1, 2' } }] },
        'chat',
      ),
    ).toBe('1, 2')
    expect(
      fingerprintText(
        {
          status: 'completed',
          output: [{ type: 'message', content: [{ type: 'output_text', text: '3, 4' }] }],
        },
        'responses',
      ),
    ).toBe('3, 4')
    expect(
      fingerprintText(
        { stop_reason: 'end_turn', content: [{ type: 'text', text: '5, 6' }] },
        'messages',
      ),
    ).toBe('5, 6')
  })

  // A truncated response can still contain plausible numbers and HTTP success.
  // Completion metadata must keep that partial sequence outside the identity analysis.
  it('rejects truncation, refusal, and tool output', () => {
    expect(() =>
      fingerprintText(
        { choices: [{ finish_reason: 'length', message: { content: '1, 2' } }] },
        'chat',
      ),
    ).toThrow('incompleteReply')
    expect(() => fingerprintText({ status: 'incomplete', output: [] }, 'responses')).toThrow(
      'incompleteReply',
    )
    expect(() =>
      fingerprintText(
        { stop_reason: 'max_tokens', content: [{ type: 'text', text: '1, 2' }] },
        'messages',
      ),
    ).toThrow('incompleteReply')
    expect(() =>
      fingerprintText(
        { choices: [{ finish_reason: 'stop', message: { content: '1', refusal: 'refused' } }] },
        'chat',
      ),
    ).toThrow('incompleteReply')
    expect(() =>
      fingerprintText(
        { choices: [{ finish_reason: 'stop', message: { content: '1', tool_calls: [{}] } }] },
        'chat',
      ),
    ).toThrow('incompleteReply')
  })

  // The request carries its key only in authorization headers to the chosen destination.
  // Cookies, redirects, and referrers are excluded independently of fetch defaults.
  it('sends one bounded direct request without a proxy fallback', async () => {
    const fetchMock = vi.fn().mockResolvedValue({
      ok: true,
      json: async () => ({ choices: [{ finish_reason: 'stop', message: { content: '1, 2' } }] }),
    })
    vi.stubGlobal('fetch', fetchMock)
    await expect(
      requestFingerprintSample(config, 'sample prompt', new AbortController().signal),
    ).resolves.toBe('1, 2')
    expect(fetchMock).toHaveBeenCalledTimes(1)
    const [url, options] = fetchMock.mock.calls[0]
    expect(url).toBe('https://example.com/v1/chat/completions')
    expect(options).toMatchObject({
      credentials: 'omit',
      redirect: 'error',
      referrerPolicy: 'no-referrer',
      headers: { Authorization: 'Bearer sample-only-key' },
    })
    expect(JSON.parse(options.body)).toMatchObject({
      model: 'sample-model',
      stream: false,
      max_completion_tokens: 4096,
    })
    expect(options.body).not.toContain(config.apiKey)
  })

  // Messages endpoints use their native key header and completion contract.
  // The form's explicit protocol selection determines the payload without retrying another format.
  it('uses native Messages authentication and budget', async () => {
    const fetchMock = vi.fn().mockResolvedValue({
      ok: true,
      json: async () => ({ stop_reason: 'end_turn', content: [{ type: 'text', text: '1' }] }),
    })
    vi.stubGlobal('fetch', fetchMock)
    await requestFingerprintSample(
      { ...config, protocol: 'messages' },
      'prompt',
      new AbortController().signal,
    )
    const options = fetchMock.mock.calls[0][1]
    expect(options.headers['x-api-key']).toBe(config.apiKey)
    expect(options.headers.Authorization).toBeUndefined()
    expect(JSON.parse(options.body)).toMatchObject({ max_tokens: 4096, stream: false })
  })

  // Provider error bodies can contain sensitive configuration and should remain unread.
  // A failed paid request stops immediately and exposes only its HTTP status.
  it('keeps provider error payloads private and avoids retries', async () => {
    const json = vi.fn()
    const fetchMock = vi.fn().mockResolvedValue({ ok: false, status: 429, json })
    vi.stubGlobal('fetch', fetchMock)
    await expect(
      requestFingerprintSample(config, 'prompt', new AbortController().signal),
    ).rejects.toThrow('http:429')
    expect(json).not.toHaveBeenCalled()
    expect(fetchMock).toHaveBeenCalledTimes(1)
  })

  // Page cancellation must reach fetch after request admission, even while awaiting the response.
  // The rejected run exposes cancellation rather than a fingerprint verdict.
  it('forwards cancellation to an in-flight request', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(
        (_url, options: RequestInit) =>
          new Promise((_resolve, reject) => {
            options.signal?.addEventListener('abort', () =>
              reject(new DOMException('Cancelled', 'AbortError')),
            )
          }),
      ),
    )
    const controller = new AbortController()
    const pending = requestFingerprintSample(config, 'prompt', controller.signal)
    controller.abort()
    await expect(pending).rejects.toMatchObject({ name: 'AbortError' })
  })
})
