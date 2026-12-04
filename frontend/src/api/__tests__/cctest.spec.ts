import { afterEach, describe, expect, it, vi } from 'vitest'
import { readCCTest, startCCTest } from '../cctest'

// cctest.spec.ts verifies the browser relay contract with mocked fetch responses.
// No vendor or model request is sent. Authentication remains site-specific in
// headers, vendor keys stay in JSON, and ambiguous paid calls receive no retries.

// Fixture credentials are deliberately distinct and remain within the mocked request boundary.
const input = {
  service_key: 'vendor-only',
  api_key: 'target-only',
  url: 'https://example.com',
  model: 'claude-example',
  consent: true,
  check_token_usage: false,
}
afterEach(() => vi.unstubAllGlobals())

describe('CCTest browser relay', () => {
  // Paid calls must bypass the shared client's automatic session replay behavior.
  // The request carries the site token only in Authorization and forbids redirects.
  it('keeps independent authorization and dispatches the confirmed request once', async () => {
    const fetch = vi
      .fn()
      .mockResolvedValue(
        new Response(JSON.stringify({ code: 0, data: { taskId: 'task-example' } })),
      )
    vi.stubGlobal('fetch', fetch)
    expect(await startCCTest(input, 'site-only', new AbortController().signal)).toEqual({
      taskId: 'task-example',
    })
    expect(fetch).toHaveBeenCalledTimes(1)
    const [url, options] = fetch.mock.calls[0]
    expect(url).toBe('/api/v1/model-quality/cctest/tasks')
    expect(options.headers.Authorization).toBe('Bearer site-only')
    expect(JSON.parse(options.body)).toEqual(input)
    expect(options.redirect).toBe('error')
    expect(options.credentials).toBe('omit')
    expect(options.referrerPolicy).toBe('no-referrer')
  })

  // A broken connection does not establish whether a paid vendor task started.
  // The client returns uncertainty without retrying or exposing the raw transport message.
  it('does not retry or leak raw errors after an uncertain submission', async () => {
    const fetch = vi.fn().mockRejectedValue(new Error('target-only transport details'))
    vi.stubGlobal('fetch', fetch)
    await expect(startCCTest(input, 'site-only', new AbortController().signal)).rejects.toThrow(
      'CCTEST_SUBMISSION_UNKNOWN',
    )
    expect(fetch).toHaveBeenCalledTimes(1)
  })

  // Read recovery has no target key and never reaches the paid admission path.
  // A vendor authorization error remains distinct from an expired local site session.
  it('uses a body-carried service key for reads and preserves vendor auth errors', async () => {
    const fetch = vi
      .fn()
      .mockResolvedValue(
        new Response(JSON.stringify({ code: 502, reason: 'CCTEST_AUTH' }), { status: 502 }),
      )
    vi.stubGlobal('fetch', fetch)
    await expect(
      readCCTest('task-example', 'vendor-only', 'site-only', new AbortController().signal),
    ).rejects.toThrow('CCTEST_AUTH')
    const [url, options] = fetch.mock.calls[0]
    expect(url).toBe('/api/v1/model-quality/cctest/tasks/task-example/read')
    expect(JSON.parse(options.body)).toEqual({ service_key: 'vendor-only' })
    expect(fetch).toHaveBeenCalledTimes(1)
  })
})
