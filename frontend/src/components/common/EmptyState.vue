<template>
  <div class="empty-state">
    <!-- Subtle orbital route hairline flanks the medallion so empty states share the gateway motif. -->
    <div class="relative mb-5 flex w-full max-w-[14rem] items-center justify-center">
      <svg
        viewBox="0 0 224 24"
        aria-hidden="true"
        class="pointer-events-none absolute inset-x-0 top-1/2 h-6 w-full -translate-y-1/2 text-gray-900 dark:text-dark-100"
      >
        <path
          d="M 4 12 C 36 8, 62 10, 82 12 M 142 12 C 162 14, 188 16, 220 12"
          fill="none"
          stroke="currentColor"
          stroke-opacity="0.14"
          stroke-width="1"
          stroke-linecap="round"
        />
        <circle cx="82" cy="12" r="1.75" class="fill-primary-600/65 dark:fill-primary-400/65" />
        <circle cx="142" cy="12" r="1.75" fill="currentColor" fill-opacity="0.22" />
      </svg>
      <div
        class="relative z-10 flex h-14 w-14 items-center justify-center rounded-full border border-black/[0.08] bg-[color:var(--tr-color-surface)] dark:border-white/[0.10]"
      >
        <slot name="icon">
          <component v-if="icon" :is="icon" class="empty-state-icon h-7 w-7" aria-hidden="true" />
          <Icon name="inbox" size="md" v-else class="empty-state-icon h-7 w-7" />
        </slot>
      </div>
    </div>

    <h3 class="empty-state-title">
      {{ displayTitle }}
    </h3>

    <p v-if="description" class="empty-state-description">
      {{ description }}
    </p>

    <div v-if="actionText || $slots.action" class="mt-6">
      <slot name="action">
        <component
          :is="actionTo ? 'RouterLink' : 'button'"
          v-if="actionText"
          :to="actionTo"
          @click="!actionTo && $emit('action')"
          class="btn btn-primary"
        >
          <Icon v-if="actionIcon" name="plus" size="sm" />
          {{ actionText }}
        </component>
      </slot>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { Component } from 'vue'
import Icon from '@/components/icons/Icon.vue'

/**
 * EmptyState.vue renders an empty result message with an optional action and icon.
 * Named slots replace the default icon or action, the title defaults to the translated
 * empty label, and action links use RouterLink while buttons emit an action event.
 */

/**
 * The i18n translator resolves this component's message keys using the current
 * application locale and its configured translation catalog.
 */
const { t } = useI18n()

/**
 * Props describes the caller supplied values consumed by EmptyState.
 */
interface Props {
  icon?: Component | string /* custom heading icon */
  title?: string /* displayed heading text */
  description?: string /* optional explanatory text */
  actionText?: string /* default action label */
  actionTo?: string | object /* action navigation destination */
  actionIcon?: boolean /* action plus icon visibility */
  message?: string /* unused message prop */
}

/**
 * props supplies empty state content and the default action; named slots can replace
 * the icon and action presentation.
 */
const props = withDefaults(defineProps<Props>(), {
  description: '',
  actionIcon: true,
})

/**
 * displayTitle prefers a supplied title and otherwise uses the translated empty result
 * heading.
 */
const displayTitle = computed(() => props.title || t('common.noData'))

/**
 * The action event asks the parent to handle the default button when no navigation
 * destination is configured.
 */
defineEmits(['action'])
</script>
