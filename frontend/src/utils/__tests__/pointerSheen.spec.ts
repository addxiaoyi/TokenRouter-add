import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

// pointerSheen.spec.ts verifies the delegated card light tracker: one frame per pointer
// burst, coordinates written as percentages on the hovered sheet, the data-sheen marker
// moving between sheets, and no installation under reduced motion or on touch devices.
// Module resets give each case a fresh installed flag.

describe('installPointerSheen', () => {
  let frameQueue: FrameRequestCallback[] = []
  let reduceMotion = false
  let hoverCapable = true
  let cleanup: (() => void) | null = null

  beforeEach(() => {
    vi.resetModules()
    frameQueue = []
    reduceMotion = false
    hoverCapable = true
    vi.spyOn(window, 'requestAnimationFrame').mockImplementation((cb) => {
      frameQueue.push(cb)
      return frameQueue.length
    })
    vi.spyOn(window, 'cancelAnimationFrame').mockImplementation(() => {})
    vi.spyOn(window, 'matchMedia').mockImplementation(
      (query: string) =>
        ({
          matches: query.includes('reduced-motion') ? reduceMotion : hoverCapable,
        }) as unknown as MediaQueryList,
    )
  })

  afterEach(() => {
    cleanup?.()
    cleanup = null
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  // makeSheet appends a hoverable card with a fixed 200 by 100 box at the origin.
  function makeSheet(): HTMLElement {
    const sheet = document.createElement('article')
    sheet.className = 'card card-hover'
    sheet.innerHTML = '<span class="inner">Model</span>'
    sheet.getBoundingClientRect = () => ({ left: 0, top: 0, width: 200, height: 100 }) as DOMRect
    document.body.appendChild(sheet)
    return sheet
  }

  // dispatchMove fires a mouse pointermove from the given element at client coordinates.
  function dispatchMove(element: Element, x: number, y: number) {
    const event = new MouseEvent('pointermove', { bubbles: true, clientX: x, clientY: y })
    Object.defineProperty(event, 'pointerType', { value: 'mouse' })
    element.dispatchEvent(event)
  }

  // A mouse moves twice across a nested element inside a card within one frame. The
  // tracker must queue one frame, then light the card at the latest pointer position.
  it('writes percentage coordinates on the hovered sheet once per frame', async () => {
    const { installPointerSheen } = await import('../pointerSheen')
    cleanup = installPointerSheen()
    const sheet = makeSheet()

    dispatchMove(sheet.querySelector('.inner')!, 20, 10)
    dispatchMove(sheet.querySelector('.inner')!, 50, 25)
    expect(frameQueue).toHaveLength(1)
    frameQueue.shift()?.(16)

    expect(sheet.style.getPropertyValue('--sheen-x')).toBe('25.0%')
    expect(sheet.style.getPropertyValue('--sheen-y')).toBe('25.0%')
    expect(sheet.hasAttribute('data-sheen')).toBe(true)
  })

  // The pointer leaves the card for the page background. The previously lit card must
  // lose its marker so its light fades out.
  it('clears the marker when the pointer leaves every sheet', async () => {
    const { installPointerSheen } = await import('../pointerSheen')
    cleanup = installPointerSheen()
    const sheet = makeSheet()

    dispatchMove(sheet, 10, 10)
    frameQueue.shift()?.(16)
    dispatchMove(document.body, 400, 400)
    frameQueue.shift()?.(16)

    expect(sheet.hasAttribute('data-sheen')).toBe(false)
  })

  // Reduced motion or a hoverless touch device is active at startup. The tracker must not
  // listen at all, so cards never receive coordinates or the marker.
  it.each([
    ['reduced motion', true, true],
    ['touch device', false, false],
  ])('does not install under %s', async (_label, reduced, hover) => {
    reduceMotion = reduced
    hoverCapable = hover
    const { installPointerSheen } = await import('../pointerSheen')
    cleanup = installPointerSheen()
    const sheet = makeSheet()

    dispatchMove(sheet, 10, 10)
    expect(frameQueue).toHaveLength(0)
    expect(sheet.hasAttribute('data-sheen')).toBe(false)
  })
})
