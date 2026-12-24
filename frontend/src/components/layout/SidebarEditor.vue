<template>
  <BaseDialog
    show
    trap-focus
    :title="t('nav.sidebar.customize') + ' · ' + t('nav.sidebar.' + workspace)"
    @close="emit('close')"
  >
    <p class="mb-4 text-sm leading-relaxed text-gray-600 dark:text-dark-300">
      {{ t('nav.sidebar.editHint') }}
    </p>
    <section v-for="section in sections" :key="section.key" class="mb-5 last:mb-0">
      <h4
        class="mb-1.5 flex items-center gap-2 text-xs font-semibold text-gray-600 dark:text-dark-300"
      >
        {{ t('nav.sidebar.' + section.key) }}
        <span class="h-px flex-1 bg-black/[0.08] dark:bg-white/10"></span>
      </h4>
      <VueDraggable
        :model-value="section.items"
        handle=".sidebar-grip"
        ghost-class="bg-primary-50"
        @update:model-value="setOrder(section.key, $event)"
      >
        <div
          v-for="(item, index) in section.items"
          :key="item.path"
          class="flex min-h-11 items-center rounded-control hover:bg-black/[0.035] dark:hover:bg-white/5"
        >
          <button
            type="button"
            class="sidebar-grip row-action touch-none cursor-grab active:cursor-grabbing"
            :title="t('nav.sidebar.move', { label: item.label })"
            :aria-label="t('nav.sidebar.move', { label: item.label })"
            aria-keyshortcuts="ArrowUp ArrowDown"
            :disabled="section.items.length === 1"
            @keydown.up.prevent="move(section, index, -1)"
            @keydown.down.prevent="move(section, index, 1)"
          >
            <Icon name="grip" class="pointer-events-none" size="md" :animate-on-hover="false" />
          </button>
          <span
            class="min-w-0 flex-1 break-words text-sm font-medium"
            :class="{
              'text-gray-500 line-through dark:text-dark-400': draft.hidden.includes(item.path),
            }"
          >
            {{ item.label }}
          </span>
          <button
            type="button"
            class="row-action"
            :class="{ 'text-amber-600 dark:text-amber-400': section.key === 'favorites' }"
            :title="
              t(section.key === 'favorites' ? 'nav.sidebar.unpin' : 'nav.sidebar.pin', {
                label: item.label,
              })
            "
            :aria-pressed="section.key === 'favorites'"
            @click="toggleFavorite(item.path)"
          >
            <Icon
              name="favorite"
              size="md"
              :class="{ 'fill-current': section.key === 'favorites' }"
              :animate-on-hover="false"
            />
          </button>
          <button
            type="button"
            class="row-action"
            :title="
              t(draft.hidden.includes(item.path) ? 'nav.sidebar.show' : 'nav.sidebar.hide', {
                label: item.label,
              })
            "
            :aria-pressed="!draft.hidden.includes(item.path)"
            @click="toggleVisibility(item.path)"
          >
            <Icon
              :name="draft.hidden.includes(item.path) ? 'eyeOff' : 'eye'"
              size="md"
              :animate-on-hover="false"
            />
          </button>
        </div>
      </VueDraggable>
    </section>
    <template #footer>
      <button type="button" class="btn btn-secondary mr-auto" @click="draft = defaultSidebar()">{{
        t('common.reset')
      }}</button>
      <button type="button" class="btn btn-secondary" @click="emit('close')">{{
        t('common.cancel')
      }}</button>
      <button type="button" class="btn btn-primary" @click="emit('save', draft)">{{
        t('common.save')
      }}</button>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, ref, toRaw } from 'vue'
import { useI18n } from 'vue-i18n'
import { VueDraggable } from 'vue-draggable-plus'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import type { NavItem } from './navigationItems'
import {
  arrangeSidebar,
  defaultSidebar,
  type SidebarPreferences,
  type SidebarSection,
} from './sidebarPreferences'

// SidebarEditor.vue edits one workspace in a draft owned by the open dialog.
// The parent mounts a fresh editor for each session. Closing discards pending
// changes and saving publishes all three preferences together.
const props = defineProps<{
  workspace: string // Selected workspace name.
  catalog: SidebarSection[] // All authorized sections.
  preferences: SidebarPreferences // Last saved layout.
}>()
const emit = defineEmits<{ close: []; save: [preferences: SidebarPreferences] }>()
const { t } = useI18n()
const draft = ref(structuredClone(toRaw(props.preferences)))
const sections = computed(() => arrangeSidebar(props.catalog, draft.value, () => true))

// setOrder persists only route identifiers so labels stay reactive across locales.
function setOrder(key: string, items: NavItem[]) {
  const paths = items.map((item) => item.path)
  if (key === 'favorites') draft.value.favorites = paths
  else draft.value.order[key] = paths
}

// move gives keyboard users the same within-section ordering as dragging.
function move(section: SidebarSection, index: number, offset: number) {
  const target = index + offset
  const items = [...section.items]
  if (!items[target]) return
  const [item] = items.splice(index, 1)
  items.splice(target, 0, item)
  setOrder(section.key, items)
}

// toggleFavorite restores hidden entries when they become pinned shortcuts.
function toggleFavorite(path: string) {
  const layout = draft.value
  if (layout.favorites.includes(path)) {
    layout.favorites = layout.favorites.filter((entry) => entry !== path)
    return
  }
  layout.hidden = layout.hidden.filter((entry) => entry !== path)
  layout.favorites.push(path)
}

// toggleVisibility returns hidden favorites to their original group for recovery.
function toggleVisibility(path: string) {
  const layout = draft.value
  if (layout.hidden.includes(path)) {
    layout.hidden = layout.hidden.filter((entry) => entry !== path)
    return
  }
  layout.favorites = layout.favorites.filter((entry) => entry !== path)
  layout.hidden.push(path)
}
</script>

<style scoped>
.row-action {
  @apply inline-flex h-11 w-11 shrink-0 items-center justify-center rounded-control hover:bg-black/5 focus-visible:ring-2 focus-visible:ring-primary-500 disabled:opacity-30 dark:hover:bg-white/10 sm:h-9 sm:w-9;
}
.row-action:not([aria-pressed='true']),
.sidebar-grip {
  @apply text-gray-500 dark:text-dark-400;
}
</style>
