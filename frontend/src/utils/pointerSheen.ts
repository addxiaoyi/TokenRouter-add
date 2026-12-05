// pointerSheen.ts drives the hover light on .card-hover sheets with one delegated
// pointermove listener for the whole document. The handler records the latest pointer
// position and writes --sheen-x / --sheen-y on the hovered sheet inside a single
// requestAnimationFrame, so continuous mouse movement costs one style write per frame.
//
// Only mouse pointers on devices that report hover receive the effect, and reduced-motion
// preference disables it entirely. The tracker marks a sheet with data-sheen while it is
// lit; CSS reveals the light only on marked sheets, so untracked environments never show
// a static glow.

// SHEEN_SELECTOR names the surfaces that receive pointer-following light.
const SHEEN_SELECTOR = '.card-hover'

// installed prevents duplicate document listeners when bootstrap runs more than once.
let installed = false

// installPointerSheen registers the delegated listener once and returns a cleanup function.
// It does nothing outside the browser, under reduced motion, or on hoverless devices.
export function installPointerSheen(): () => void {
  if (installed || typeof window === 'undefined' || typeof document === 'undefined') {
    return () => {}
  }
  if (typeof window.matchMedia === 'function') {
    const reduced = window.matchMedia('(prefers-reduced-motion: reduce)').matches
    const hoverCapable = window.matchMedia('(hover: hover) and (pointer: fine)').matches
    if (reduced || !hoverCapable) return () => {}
  }
  installed = true

  // Latest pointer sample and the sheet currently lit; the frame applies them together.
  let rafId = 0
  let lastX = 0
  let lastY = 0
  let target: HTMLElement | null = null
  let litSheet: HTMLElement | null = null

  // applySheen positions the light on the hovered sheet and clears the previous sheet's
  // marker when the pointer moves to another surface or leaves all sheets.
  const applySheen = () => {
    rafId = 0
    if (litSheet && litSheet !== target) {
      litSheet.removeAttribute('data-sheen')
      litSheet = null
    }
    if (!target) return
    const rect = target.getBoundingClientRect()
    if (rect.width === 0 || rect.height === 0) return
    const x = ((lastX - rect.left) / rect.width) * 100
    const y = ((lastY - rect.top) / rect.height) * 100
    target.style.setProperty('--sheen-x', `${x.toFixed(1)}%`)
    target.style.setProperty('--sheen-y', `${y.toFixed(1)}%`)
    target.setAttribute('data-sheen', '')
    litSheet = target
  }

  // handlePointerMove samples mouse movement and queues at most one frame at a time.
  const handlePointerMove = (event: PointerEvent) => {
    if (event.pointerType !== 'mouse') return
    lastX = event.clientX
    lastY = event.clientY
    const element = event.target instanceof Element ? event.target : null
    target = element?.closest<HTMLElement>(SHEEN_SELECTOR) ?? null
    if (!rafId) rafId = window.requestAnimationFrame(applySheen)
  }

  document.addEventListener('pointermove', handlePointerMove, { passive: true })

  return () => {
    document.removeEventListener('pointermove', handlePointerMove)
    if (rafId) window.cancelAnimationFrame(rafId)
    litSheet?.removeAttribute('data-sheen')
    installed = false
  }
}
