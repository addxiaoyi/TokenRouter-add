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
    <Collapse
      :id="`${id}-content`"
      :open="open"
      :unmount-on-hide="unmountOnHide"
      :aria-labelledby="`${id}-trigger`"
    >
      <slot />
    </Collapse>
  </div>
</template>

<script setup lang="ts">
import { useId } from 'vue'
import Collapse from './Collapse.vue'
import Icon from '@/components/icons/Icon.vue'

// Disclosure.vue connects a native disclosure button to a Collapse region with
// a generated identifier. Closed regions retain their children by default, so
// forms keep their state. Read-only details can opt out of retaining children
// and still let Collapse finish the exit transition before releasing them.

defineProps<{
  summaryClass?: string // Disclosure trigger class list.
  // unmountOnHide creates children on opening and releases them after the
  // closing transition. Leave it unset when closed content must retain state.
  unmountOnHide?: boolean
}>()
// id links the button and content through ARIA attributes, while open tracks
// local or parent-bound expanded state with a closed default.
const id = useId()
const open = defineModel<boolean>('open', { default: false })
</script>
