import type { ObjectDirective } from 'vue'

// scrollReveal.ts progressively reveals below-the-fold page bands using one shared
// IntersectionObserver so sections enter with a short spatial lift rather than a flat
// opacity fade. Elements reveal at most once and are unobserved immediately; the shared
// observer disconnects and is released once its last pending element settles or unmounts.
//
// Reduced-motion environments and browsers without IntersectionObserver mark elements
// visible immediately without hiding content or scheduling transitions. An optional numeric
// binding supplies a stagger delay in milliseconds through the --reveal-delay CSS variable.

// SCROLL_REVEAL_READY and SCROLL_REVEAL_VISIBLE coordinate initial spatial offset and the
// settled revealed state declared in global style.css.
const SCROLL_REVEAL_READY = 'scroll-reveal-ready'
const SCROLL_REVEAL_VISIBLE = 'scroll-reveal-visible'

// sharedObserver reuses one viewport observer across mounted sections to minimize browser
// observer allocations on long editorial pages. pendingElements tracks the elements it
// still watches so the observer can be disconnected when none remain.
let sharedObserver: IntersectionObserver | null = null
const pendingElements = new Set<HTMLElement>()

// prefersReducedMotion reports whether the active environment requests reduced motion.
function prefersReducedMotion(): boolean {
  return (
    typeof window !== 'undefined' &&
    typeof window.matchMedia === 'function' &&
    window.matchMedia('(prefers-reduced-motion: reduce)').matches
  )
}

// releaseElement stops observing the element and disconnects the shared observer once no
// pending elements remain, so idle pages hold no observer.
function releaseElement(element: HTMLElement): void {
  if (!pendingElements.delete(element)) return
  sharedObserver?.unobserve(element)
  if (pendingElements.size === 0 && sharedObserver) {
    sharedObserver.disconnect()
    sharedObserver = null
  }
}

// markVisible settles the element into its visible state and removes it from observation.
function markVisible(element: HTMLElement): void {
  element.classList.remove(SCROLL_REVEAL_READY)
  element.classList.add(SCROLL_REVEAL_VISIBLE)
  releaseElement(element)
}

// getObserver returns the lazily constructed shared IntersectionObserver when supported.
function getObserver(): IntersectionObserver | null {
  if (typeof window === 'undefined' || typeof IntersectionObserver === 'undefined') return null
  if (!sharedObserver) {
    sharedObserver = new IntersectionObserver(
      (entries) => {
        for (const entry of entries) {
          if (entry.isIntersecting) {
            markVisible(entry.target as HTMLElement)
          }
        }
      },
      { rootMargin: '0px 0px -8% 0px', threshold: 0.06 },
    )
  }
  return sharedObserver
}

// vScrollReveal applies a one-shot spatial reveal to below-the-fold sections with optional
// numeric stagger delay in milliseconds. Mount skips animation under reduced motion, and
// unmount detaches the element from the shared observer.
export const vScrollReveal: ObjectDirective<HTMLElement, number | undefined> = {
  // mounted registers the section with the shared viewport observer or settles it immediately
  // when reduced motion is enabled or IntersectionObserver is unavailable.
  mounted(element, binding) {
    const delayMs = typeof binding.value === 'number' && binding.value > 0 ? binding.value : 0
    if (delayMs > 0) {
      element.style.setProperty('--reveal-delay', `${delayMs}ms`)
    }
    const observer = prefersReducedMotion() ? null : getObserver()
    if (!observer) {
      markVisible(element)
      return
    }
    element.classList.add(SCROLL_REVEAL_READY)
    pendingElements.add(element)
    observer.observe(element)
  },

  // beforeUnmount releases the element from the shared observer so detached nodes are not
  // retained across route navigation.
  beforeUnmount(element) {
    releaseElement(element)
  },
}
