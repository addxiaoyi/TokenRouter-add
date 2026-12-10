<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'

// StaticTopography.vue renders theme-colored contour artwork for console and authentication pages.
// It displays an inline SVG immediately, then rasterizes the same paths into a PNG bitmap because
// WebKit repaints this viewport-sized decoration during long scrolling even after layer isolation.
// The PNG preserves the SVG's gradient mask and theme ink while allowing the browser to reuse
// decoded pixels. SVG remains the visible fallback until conversion finishes or when conversion
// fails, so the artwork does not disappear while the canvas is unavailable.
//
// Theme changes can overlap image decoding and PNG encoding. Each render captures a generation;
// only the latest generation may publish its bitmap, preventing a slow old palette from replacing
// newer theme colors. The component revokes an older object URL before preparing a replacement
// and revokes the current URL on unmount. Conversion failures retain the SVG fallback and report
// their cause, while stale failures are ignored because a newer render owns the visible artwork.

// Props carries the palette and image visibility supplied by the owning layout.
interface Props {
  color: string // Theme-specific contour ink.
  opacity: number // Layout-selected contour opacity.
  fadeOpacity?: number // Intermediate contour fade opacity.
}

// Layout-owned decoration settings determine both SVG pixels and displayed image opacity.
const props = withDefaults(defineProps<Props>(), { fadeOpacity: 0.55 })

// Contour dimensions govern SVG rasterization and PNG output sizing for all shared console surfaces.
const CONTOUR_WIDTH = 1440
const CONTOUR_HEIGHT = 900

// svgSource and its bitmap rendering state change with the theme, not with page scrolling.
const svgSource = computed(() => {
  const source = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1440 900" fill="none" stroke="${props.color}" stroke-width="1.1">
    <defs>
      <linearGradient id="fade" x1="0" y1="900" x2="0" y2="0" gradientUnits="userSpaceOnUse">
        <stop stop-color="white"/>
        <stop offset=".22" stop-color="white" stop-opacity="${props.fadeOpacity ?? 0.55}"/>
        <stop offset=".56" stop-color="white" stop-opacity="0"/>
      </linearGradient>
      <mask id="contours"><rect width="1440" height="900" fill="url(#fade)" stroke="none"/></mask>
    </defs>
    <g mask="url(#contours)">
      <path d="M-80 550C140 310 270 720 520 525S880 315 1070 490S1370 670 1530 425"/>
      <path d="M-80 575C145 340 280 745 525 550S885 345 1080 515S1370 695 1530 450"/>
      <path d="M-80 600C150 370 290 770 530 575S890 375 1090 540S1370 720 1530 475"/>
      <path d="M-80 625C155 400 300 795 535 600S895 405 1100 565S1370 745 1530 500"/>
      <path d="M-80 650C160 430 310 820 540 625S900 435 1110 590S1370 770 1530 525"/>
      <path d="M-80 675C165 460 320 845 545 650S905 465 1120 615S1370 795 1530 550"/>
      <path d="M-80 700C170 490 330 870 550 675S910 495 1130 640S1370 820 1530 575"/>
      <path d="M-80 725C175 520 340 895 555 700S915 525 1140 665S1370 845 1530 600"/>
      <path d="M-80 750C180 550 350 920 560 725S920 555 1150 690S1370 870 1530 625"/>
      <path d="M-80 775C185 580 360 945 565 750S925 585 1160 715S1370 895 1530 650"/>
      <path d="M-80 800C190 610 370 970 570 775S930 615 1170 740S1370 920 1530 675"/>
      <path d="M-80 825C195 640 380 995 575 800S935 645 1180 765S1370 945 1530 700"/>
      <path d="M-80 850C200 670 390 1020 580 825S940 675 1190 790S1370 970 1530 725"/>
      <path d="M-80 875C205 700 400 1045 585 850S945 705 1200 815S1370 995 1530 750"/>
    </g>
  </svg>`
  return `data:image/svg+xml,${encodeURIComponent(source)}`
})

// imageSource starts with SVG fallback; renderGeneration orders conversions; bitmapUrl owns the current releasable PNG.
const imageSource = ref(svgSource.value)
let renderGeneration = 0
let bitmapUrl: string | null = null

// rasterizeContour converts a decoded SVG to a PNG blob for repeated background painting.
// Canvas and encoding errors propagate to refreshContourBitmap, which keeps the visible SVG fallback.
async function rasterizeContour(source: string): Promise<Blob> {
  const image = new Image()
  image.src = source
  await image.decode()

  const canvas = document.createElement('canvas')
  canvas.width = CONTOUR_WIDTH
  canvas.height = CONTOUR_HEIGHT

  const context = canvas.getContext('2d')
  if (!context) throw new Error('Unable to create a 2D canvas context for contour artwork.')
  context.drawImage(image, 0, 0, CONTOUR_WIDTH, CONTOUR_HEIGHT)

  return await new Promise<Blob>((resolve, reject) => {
    canvas.toBlob((blob) => {
      if (blob) {
        resolve(blob)
        return
      }
      reject(new Error('Unable to encode contour artwork as PNG.'))
    }, 'image/png')
  })
}

// refreshContourBitmap displays the SVG while preparing a bitmap for the current theme. A
// generation number prevents overlapping decodes or encodes from publishing an obsolete palette.
// The current bitmap URL is released before replacement so repeated theme changes do not retain
// unused image resources. A completed conversion publishes only when its generation still owns
// the render state. Current conversion failures leave the already-visible SVG in place and log
// their cause; failures from superseded work do not affect the newer render or its diagnostics.
async function refreshContourBitmap(): Promise<void> {
  const generation = ++renderGeneration
  const previousUrl = bitmapUrl
  bitmapUrl = null
  imageSource.value = svgSource.value
  // Revoke before encoding so a theme change releases the previous bitmap immediately.
  if (previousUrl) URL.revokeObjectURL(previousUrl)

  try {
    const bitmap = await rasterizeContour(svgSource.value)
    if (generation !== renderGeneration) return

    bitmapUrl = URL.createObjectURL(bitmap)
    imageSource.value = bitmapUrl
  } catch (error) {
    if (generation !== renderGeneration) return
    // Keep the SVG fallback visible when this generation cannot produce a bitmap.
    console.error('Unable to rasterize contour background:', error)
  }
}

watch(svgSource, refreshContourBitmap, { immediate: true })

// onBeforeUnmount invalidates in-flight conversion and releases this instance's bitmap. A decode
// can finish after its page leaves, so invalidation keeps late work from publishing an orphan URL.
onBeforeUnmount(() => {
  renderGeneration += 1
  if (!bitmapUrl) return
  URL.revokeObjectURL(bitmapUrl)
  bitmapUrl = null
})
</script>

<template>
  <img
    :src="imageSource"
    class="h-full w-full object-cover object-bottom"
    :style="{ opacity: props.opacity }"
    alt=""
    decoding="async"
    aria-hidden="true"
  />
</template>
