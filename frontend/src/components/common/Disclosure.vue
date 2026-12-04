<template>
  <div>
    <button
      :id="`${id}-trigger`"
      type="button"
      :aria-expanded="open"
      :aria-controls="`${id}-content`"
      :class="summaryClass"
      @click="open = !open"
    >
      <Icon
        name="chevronRight"
        size="xs"
        class="inline-block shrink-0 transition-transform duration-normal"
        :class="{ 'rotate-90': open }"
        :animate-on-hover="false"
      />
      <slot name="summary" />
    </button>
    <Collapse :id="`${id}-content`" :open="open" :aria-labelledby="`${id}-trigger`">
      <slot />
    </Collapse>
  </div>
</template>

<script setup lang="ts">
import { useId } from 'vue'
import Collapse from './Collapse.vue'
import Icon from '@/components/icons/Icon.vue'

// Disclosure.vue pairs a native disclosure button with a retained Collapse region. The
// component defaults to closed and optionally syncs open state through v-model:open,
// while one generated identifier connects the expanded state, trigger, and content
// for assistive technology.

defineProps<{
  summaryClass?: string // Disclosure trigger class list.
}>()
// id links the button and content through ARIA attributes, while open tracks
// local or parent-bound expanded state with a closed default.
const id = useId()
const open = defineModel<boolean>('open', { default: false })
</script>
