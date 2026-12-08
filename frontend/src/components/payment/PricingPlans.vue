<template>
  <component
    :is="as"
    class="pricing-plans"
    :class="[
      orientation === 'horizontal' ? 'pricing-plans--horizontal' : 'pricing-plans--vertical',
      compact ? 'pricing-plans--compact' : 'pricing-plans--spaced',
      { 'pricing-plans--scale': scale && !compact },
    ]"
    :style="gridVars"
  >
    <slot />
  </component>
</template>

<script setup lang="ts">
import { computed } from 'vue'

/**
 * PricingPlans.vue arranges subscription plan cards in a responsive grid modeled after
 * Nuxt UI PricingPlans. It supports horizontal or vertical orientation, compact spacing,
 * and extra breathing room when a featured plan card is visually scaled.
 */

const props = withDefaults(
  defineProps<{
    as?: string // root HTML tag
    count?: number // number of plan cards used to compute desktop columns
    orientation?: 'horizontal' | 'vertical' // layout axis for desktop viewports
    compact?: boolean // removes horizontal gap for joined comparison tables
    scale?: boolean // widens horizontal gap when one card is scaled up
  }>(),
  {
    as: 'div',
    count: 3,
    orientation: 'horizontal',
    compact: false,
    scale: false,
  },
)

// Cap desktop columns at 3 so 4+ plans wrap cleanly into balanced rows instead of squishing.
const gridVars = computed(() => ({
  '--pricing-count': String(Math.max(1, Math.min(3, props.count || 1))),
}))
</script>

<style scoped>
.pricing-plans {
  display: flex;
  flex-direction: column;
  row-gap: 1.5rem;
}

.pricing-plans--horizontal {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
}

.pricing-plans--spaced {
  column-gap: 1.5rem;
}

.pricing-plans--compact {
  column-gap: 0;
}

@media (min-width: 768px) {
  .pricing-plans--horizontal {
    grid-template-columns: repeat(min(2, var(--pricing-count, 2)), minmax(0, 1fr));
  }
}

@media (min-width: 1024px) {
  .pricing-plans--horizontal {
    grid-template-columns: repeat(var(--pricing-count, 3), minmax(0, 1fr));
  }

  .pricing-plans--scale {
    column-gap: 2.25rem;
  }
}
</style>
