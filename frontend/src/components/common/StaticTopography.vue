<script setup lang="ts">
// StaticTopography.vue draws a resting contour background without a canvas or
// animation runtime. Firefox layouts select this component before requesting the
// WebGL renderer, retaining theme ink and opacity while avoiding shader setup,
// frame scheduling, pointer listeners, and renderer-owned resize observation.

// Props carries the theme ink and visibility supplied by the owning layout.
interface Props {
  color: string // Theme-specific contour ink.
  opacity: number // Layout-selected contour opacity.
}

// Decorative renderer options belong to the WebGL implementation, not the SVG.
// Ignore those attributes here so both renderers can share their layout caller.
defineOptions({ inheritAttrs: false })
const props = defineProps<Props>()
</script>

<template>
  <svg
    class="h-full w-full"
    viewBox="0 0 1440 900"
    preserveAspectRatio="xMidYMax slice"
    fill="none"
    stroke="currentColor"
    stroke-width="1.1"
    :style="{ color: props.color, opacity: props.opacity }"
    aria-hidden="true"
    focusable="false"
  >
    <path d="M-80 550C140 310 270 720 520 525S880 315 1070 490S1370 670 1530 425" />
    <path d="M-80 575C145 340 280 745 525 550S885 345 1080 515S1370 695 1530 450" />
    <path d="M-80 600C150 370 290 770 530 575S890 375 1090 540S1370 720 1530 475" />
    <path d="M-80 625C155 400 300 795 535 600S895 405 1100 565S1370 745 1530 500" />
    <path d="M-80 650C160 430 310 820 540 625S900 435 1110 590S1370 770 1530 525" />
    <path d="M-80 675C165 460 320 845 545 650S905 465 1120 615S1370 795 1530 550" />
    <path d="M-80 700C170 490 330 870 550 675S910 495 1130 640S1370 820 1530 575" />
    <path d="M-80 725C175 520 340 895 555 700S915 525 1140 665S1370 845 1530 600" />
    <path d="M-80 750C180 550 350 920 560 725S920 555 1150 690S1370 870 1530 625" />
    <path d="M-80 775C185 580 360 945 565 750S925 585 1160 715S1370 895 1530 650" />
    <path d="M-80 800C190 610 370 970 570 775S930 615 1170 740S1370 920 1530 675" />
    <path d="M-80 825C195 640 380 995 575 800S935 645 1180 765S1370 945 1530 700" />
    <path d="M-80 850C200 670 390 1020 580 825S940 675 1190 790S1370 970 1530 725" />
    <path d="M-80 875C205 700 400 1045 585 850S945 705 1200 815S1370 995 1530 750" />
  </svg>
</template>
