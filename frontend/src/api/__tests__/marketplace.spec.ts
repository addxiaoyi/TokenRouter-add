import { beforeEach, describe, expect, it, vi } from 'vitest'
import { getAvailableMarketplaceModels, getMarketplaceModels } from '../marketplace'

// marketplace.spec.ts verifies the separate public and authenticated catalog URLs.
// The shared client is replaced at its HTTP boundary, preserving query options
// and rejection behavior while preventing tests from accessing a real account.

// Controlled HTTP responses make scope selection and request failures directly observable.
const { get } = vi.hoisted(() => ({ get: vi.fn() }))
vi.mock('../client', () => ({ apiClient: { get } }))
vi.mock('@/i18n', () => ({ getLocale: () => 'zh-Hans' }))

describe('marketplace API scopes', () => {
  beforeEach(() => {
    get.mockReset()
  })

  // Public and personal callers use distinct URLs with capacity aggregation disabled.
  // Both return server data directly so authorization remains owned by the backend.
  it('keeps public and personal catalog endpoints separate', async () => {
    const data = [{ id: 1, is_exclusive: true }]
    get.mockResolvedValue({ data })
    expect(await getAvailableMarketplaceModels()).toBe(data)
    expect(get).toHaveBeenLastCalledWith('/marketplace/models/available', {
      params: { include_capacity: false, omit_protocol_attributes: true },
    })
    await getMarketplaceModels()
    expect(get).toHaveBeenLastCalledWith('/marketplace/models', {
      signal: undefined,
      params: {
        include_capacity: false,
        omit_protocol_attributes: true,
        summary_only: undefined,
      },
    })
  })

  // Concurrent broad reads share one in-flight request instead of downloading
  // the whole catalog once per caller; a later read after settlement refetches.
  it('shares one in-flight broad catalog request', async () => {
    const data = [{ id: 1 }]
    let resolveGet: (value: { data: typeof data }) => void = () => {}
    get.mockImplementation(
      () =>
        new Promise((resolve) => {
          resolveGet = resolve
        }),
    )
    const first = getMarketplaceModels()
    const second = getMarketplaceModels()
    expect(get).toHaveBeenCalledOnce()
    resolveGet({ data })
    await expect(first).resolves.toBe(data)
    await expect(second).resolves.toBe(data)
    get.mockResolvedValue({ data })
    await getMarketplaceModels()
    expect(get).toHaveBeenCalledTimes(2)
  })

  // An authorization error must reach the page's error state without a public retry.
  // Silent fallback would make a permission outage appear to revoke private groups.
  it('propagates personal query failures without public fallback', async () => {
    const failure = new Error('Permissions unavailable')
    get.mockRejectedValue(failure)
    await expect(getAvailableMarketplaceModels()).rejects.toBe(failure)
    expect(get).toHaveBeenCalledOnce()
  })
})
