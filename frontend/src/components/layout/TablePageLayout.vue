<template>
  <div class="table-page-layout" :class="{ 'mobile-mode': isMobile }">
    <!-- Action controls stay above the table scroll area. -->
    <div v-if="$slots.actions" class="layout-section-fixed">
      <slot name="actions" />
    </div>

    <!-- Search and filters stay above the table scroll area. -->
    <div v-if="$slots.filters" class="layout-section-fixed">
      <slot name="filters" />
    </div>

    <!-- The table owns the scrollable content area. -->
    <div class="layout-section-scrollable">
      <div class="table-scroll-container" :class="{ 'table-ledger': !isMobile }">
        <slot name="table" />
        <!--
          Desktop pagination stays inside the card frame while the table body scrolls
          independently.
        -->
        <div v-if="$slots.pagination" class="table-pagination-footer">
          <slot name="pagination" />
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, onMounted, onUnmounted } from 'vue'
import { TABLE_DESKTOP_MIN_WIDTH } from '@/constants/layout'

// TablePageLayout.vue arranges action and filter slots above a table card with an
// optional pagination footer. Desktop layout receives remaining height through the
// AppLayout flex chain and scrolls table content, while mobile layout lets the page grow
// with its contents.

// isMobile records whether the browser width falls below the shared table breakpoint,
// selecting document scrolling or the desktop table card layout.
const isMobile = ref(false)

// checkMobile updates mobile layout from the current browser width.
//
// It requires window and runs on mount and resize; the matching listener is removed when
// this table page layout unmounts.
const checkMobile = () => {
  isMobile.value = window.innerWidth < TABLE_DESKTOP_MIN_WIDTH
}

// Read the current width before subscribing to resize so the mounted table receives the
// appropriate scrolling layout immediately and on later viewport changes.
onMounted(() => {
  checkMobile()
  window.addEventListener('resize', checkMobile)
})

// Remove the resize callback when the layout unmounts so later viewport changes cannot
// update a detached table layout instance.
onUnmounted(() => {
  window.removeEventListener('resize', checkMobile)
})
</script>

<style scoped>
/*
 * Desktop height comes from the AppLayout flex chain, allowing the table to fill
 * remaining space; mobile rules restore natural content height.
 */
.table-page-layout {
  @apply flex flex-1 flex-col min-h-0;
}

.layout-section-fixed {
  @apply flex-shrink-0;
}

/*
 * Adjacent tool groups use eight pixels of spacing; the final tool group leaves
 * sixteen pixels before the table card.
 */
.layout-section-fixed + .layout-section-fixed {
  @apply mt-2;
}

.layout-section-fixed + .layout-section-scrollable {
  @apply mt-4;
}

.layout-section-scrollable {
  @apply flex-1 min-h-0 flex flex-col;
}

/*
 * The desktop container pairs with the shared `.table-ledger` translucent folio surface to
 * hold a flexible scroll area and fixed pagination footer without heavy side box walls.
 */
.table-scroll-container {
  @apply flex h-full flex-col overflow-hidden;
}

.table-scroll-container :deep(.table-wrapper) {
  @apply flex-1 overflow-x-auto overflow-y-auto;
  /*
   * Reserve the vertical scrollbar gutter so column positions remain stable as rows
   * begin or stop requiring vertical scrolling.
   */
  scrollbar-gutter: stable;
}

.table-scroll-container :deep(table) {
  @apply w-full;
  min-width: max-content; /* Content width can exceed the card and scroll horizontally. */
  display: table; /* Table display keeps header and body columns in the same layout. */
}

.table-scroll-container :deep(thead) {
  /*
   * An opaque palette-aligned header surface covers scrolled rows and keeps sticky
   * header text readable against the moving table body in every theme palette.
   */
  background-color: var(--table-header-bg);
}

.table-scroll-container :deep(tbody) {
  /* The body retains its browser table-row-group display. */
}

.table-scroll-container :deep(th) {
  /*
   * Sentence-case table headings keep column metadata calm and immediately scannable
   * over the open ledger without wide-tracked all-caps noise.
   */
  @apply border-b border-black/[0.08] px-4 py-3 text-left font-sans text-[13px] font-medium tracking-[0.01em] text-gray-600 dark:border-white/[0.08] dark:text-dark-300;
}

.table-scroll-container :deep(td) {
  @apply border-b border-black/[0.055] px-4 py-3.5 text-sm tabular-nums text-gray-950 dark:border-white/[0.055] dark:text-dark-50;
}

.table-scroll-container :deep(tbody tr) {
  @apply transition-[background-color,box-shadow] duration-fast hover:bg-white/70 dark:hover:bg-white/[0.045];
}

.table-scroll-container :deep(tbody tr:hover) {
  box-shadow: inset 2.5px 0 0 rgb(var(--color-primary-500));
}

/*
 * The desktop footer stays in the table frame while its sibling body region consumes
 * the available scrolling height.
 */
.table-pagination-footer {
  @apply flex-shrink-0;
}

.table-pagination-footer:empty {
  display: none;
}

.table-page-layout:not(.mobile-mode) .table-pagination-footer {
  @apply border-t border-black/[0.08] dark:border-white/[0.07];
  background-color: var(--table-footer-bg);
}

/*
 * Pagination inherits the card frame and footer background; remove its own outer
 * border and background while keeping its padding and control sizing, which match
 * the table header height.
 */
.table-page-layout:not(.mobile-mode) .table-pagination-footer :deep(.pagination-root) {
  border-top: 0;
  background: transparent;
}

/* Mobile pages grow with table content. */
.table-page-layout.mobile-mode {
  /*
   * Natural card height lets subsequent mobile sections follow the table, with
   * document scrolling handling the accumulated page height.
   */
  @apply h-auto flex-none;
}

.table-page-layout.mobile-mode .table-scroll-container {
  @apply h-auto overflow-visible border-none bg-transparent shadow-none;
}

.table-page-layout.mobile-mode .layout-section-scrollable {
  @apply flex-none min-h-fit;
}

.table-page-layout.mobile-mode .table-pagination-footer {
  @apply mt-4;
}

.table-page-layout.mobile-mode .table-scroll-container :deep(table) {
  @apply flex-none;
  display: table;
  min-width: 100%;
}
</style>
