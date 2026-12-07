import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import {
  fingerprintEndpoint,
  fingerprintText,
  requestFingerprintSample,
} from '../directFingerprint'
import FingerprintRunStatus from '../FingerprintRunStatus.vue'
import zh from '@/i18n/locales/zh/quality'

// directFingerprint.spec.ts exercises destination handling and completed-text
// admission without contacting any model service. Mocked requests verify where
// credentials travel, which protocol fields are sent, and how incomplete replies
// remain operational failures instead of model identity classifications.
// Byte-split SSE fixtures and the output pane also cover provisional text,
// visible execution states, clock cleanup and interruption without paid calls.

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
      stream: true,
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
    expect(JSON.parse(options.body)).toMatchObject({ max_tokens: 4096, stream: true })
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

  // SSE event and UTF-8 character boundaries may arrive in separate reads.
  // All three protocols publish provisional text and preserve their own termination contract.
  it.each([
    {
      protocol: 'chat' as const,
      frames: [
        { choices: [{ index: 0, delta: { content: '数字 1, ' } }] },
        { choices: [{ index: 0, delta: { content: '2' }, finish_reason: 'stop' }] },
        '[DONE]',
      ],
    },
    {
      protocol: 'responses' as const,
      frames: [
        { type: 'response.output_text.delta', delta: '数字 1, ' },
        { type: 'response.output_text.delta', delta: '2' },
        {
          type: 'response.completed',
          response: {
            status: 'completed',
            output: [{ type: 'message', content: [{ type: 'output_text', text: '数字 1, 2' }] }],
          },
        },
      ],
    },
    {
      protocol: 'messages' as const,
      frames: [
        { type: 'content_block_start', index: 0, content_block: { type: 'text', text: '' } },
        { type: 'content_block_delta', index: 0, delta: { type: 'text_delta', text: '数字 1, 2' } },
        { type: 'message_delta', delta: { stop_reason: 'end_turn' } },
        { type: 'message_stop' },
      ],
    },
  ])('decodes split $protocol events and emits cumulative text', async ({ protocol, frames }) => {
    const bytes = new TextEncoder().encode(
      ': keepalive\r\n\r\n' +
        frames
          .map(
            (frame) => `data: ${typeof frame === 'string' ? frame : JSON.stringify(frame)}\r\n\r\n`,
          )
          .join(''),
    )
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(
        new Response(
          new ReadableStream({
            start(controller) {
              for (const byte of bytes) controller.enqueue(new Uint8Array([byte]))
              controller.close()
            },
          }),
          { headers: { 'Content-Type': 'text/event-stream' } },
        ),
      ),
    )
    const progress = vi.fn()
    await expect(
      requestFingerprintSample(
        { ...config, protocol },
        'prompt',
        new AbortController().signal,
        progress,
      ),
    ).resolves.toBe('数字 1, 2')
    expect(progress).toHaveBeenCalledWith({ phase: 'waiting', text: '' })
    expect(progress).toHaveBeenLastCalledWith({ phase: 'streaming', text: '数字 1, 2' })
  })

  // A real stream publishes before the HTTP body closes. A later broken
  // connection leaves that display text available while rejecting the sample.
  it('publishes received text before completion and rejects a broken stream', async () => {
    let source!: ReadableStreamDefaultController<Uint8Array>
    const cancelled = vi.fn()
    const stream = new ReadableStream<Uint8Array>({
      start(controller) {
        source = controller
      },
      cancel: cancelled,
    })
    vi.stubGlobal(
      'fetch',
      vi
        .fn()
        .mockResolvedValue(
          new Response(stream, { headers: { 'Content-Type': 'text/event-stream' } }),
        ),
    )
    const progress = vi.fn()
    const pending = requestFingerprintSample(
      config,
      'prompt',
      new AbortController().signal,
      progress,
    )
    const rejected = expect(pending).rejects.toThrow('incompleteReply')
    source.enqueue(new TextEncoder().encode('data: {"choices":[{"delta":{"content":"1, 2"}}]}\n\n'))
    await flushPromises()
    expect(progress).toHaveBeenLastCalledWith({ phase: 'streaming', text: '1, 2' })
    source.close()
    await rejected
  })

  // Each protocol can terminate unsuccessfully after emitting plausible integers.
  // Truncation and tool work never become validated input for local attribution.
  it.each([
    ['chat', { choices: [{ delta: { content: '1, 2' }, finish_reason: 'length' }] }],
    ['chat', { choices: [{ delta: { tool_calls: [{}] } }] }],
    ['responses', { type: 'response.incomplete' }],
    ['responses', { type: 'response.output_item.added', item: { type: 'function_call' } }],
    ['messages', { type: 'message_delta', delta: { stop_reason: 'max_tokens' } }],
    ['messages', { type: 'content_block_start', content_block: { type: 'tool_use' } }],
  ] as const)('rejects unsuccessful streamed %s termination', async (protocol, event) => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(
        new Response(`data: ${JSON.stringify(event)}\n\n`, {
          headers: { 'Content-Type': 'text/event-stream' },
        }),
      ),
    )
    await expect(
      requestFingerprintSample({ ...config, protocol }, 'prompt', new AbortController().signal),
    ).rejects.toThrow('incompleteReply')
  })

  // Waiting, receiving and interrupted states remain visible beside actual text.
  // Cancelling emits a parent action, and terminal state freezes the elapsed clock.
  it('renders live progress and keeps interrupted output inspectable', async () => {
    vi.useFakeTimers()
    const wrapper = mount(FingerprintRunStatus, {
      props: {
        phase: 'waiting',
        running: true,
        startedAt: Date.now(),
        activeIndex: 0,
        completed: 0,
        samples: ['', '', ''],
        error: '',
      },
      global: {
        plugins: [createI18n({ legacy: false, locale: 'zh', messages: { zh: { quality: zh } } })],
      },
    })
    try {
      expect(wrapper.text()).toContain('等待模型正文')
      expect(wrapper.findAll('button')[0].classes()).toContain('btn-primary')
      await wrapper.setProps({ phase: 'streaming', samples: ['1, 2', '', ''] })
      expect(wrapper.get('#fingerprint-live-output').text()).toBe('1, 2')
      expect(wrapper.get('#fingerprint-live-output').attributes('aria-live')).toBeUndefined()
      await vi.advanceTimersByTimeAsync(2100)
      expect(wrapper.text()).toContain('0:02')
      await wrapper.findAll('button').at(-1)!.trigger('click')
      expect(wrapper.emitted('cancel')).toHaveLength(1)
      await wrapper.setProps({ phase: 'cancelled', running: false, error: '已取消' })
      expect(wrapper.get('[role="alert"]').text()).toBe('已取消')
      await vi.advanceTimersByTimeAsync(3000)
      expect(wrapper.text()).toContain('0:02')
      expect(wrapper.get('#fingerprint-live-output').text()).toBe('1, 2')
      await wrapper.findAll('button')[1].trigger('click')
      expect(wrapper.findAll('button')[1].classes()).toContain('btn-primary')
      expect(wrapper.findAll('button')[0].classes()).toContain('btn-secondary')
      expect(wrapper.get('#fingerprint-live-output').text()).toContain('尚未收到')
    } finally {
      wrapper.unmount()
    }
  })
})
