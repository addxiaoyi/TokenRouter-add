<template>
  <component :is="as" class="page-logos relative overflow-hidden">
    <h2
      v-if="title"
      class="page-logos__title text-center text-sm font-medium tracking-[0.04em] text-gray-600 dark:text-dark-300"
    >
      {{ title }}
    </h2>

    <div
      v-if="marquee"
      class="page-logos__marquee"
      :class="{ 'mt-7': Boolean(title), 'page-logos__marquee--paused': pauseOnHover }"
    >
      <div class="page-logos__track">
        <div
          v-for="repeat in 2"
          :key="repeat"
          class="page-logos__group"
          :aria-hidden="repeat > 1 ? true : undefined"
        >
          <slot>
            <span v-for="(item, index) in items" :key="index" class="page-logos__item">
              <img
                v-if="item.src"
                :src="item.src"
                :alt="item.alt || item.label || ''"
                class="h-7 w-auto object-contain"
              />
              <span v-else-if="item.label" class="text-sm font-medium">{{ item.label }}</span>
            </span>
          </slot>
        </div>
      </div>
    </div>

    <div
      v-else
      class="flex flex-wrap items-center justify-around gap-x-10 gap-y-6"
      :class="{ 'mt-7': Boolean(title) }"
    >
      <slot>
        <span v-for="(item, index) in items" :key="index" class="page-logos__item">
          <img
            v-if="item.src"
            :src="item.src"
            :alt="item.alt || item.label || ''"
            class="h-7 w-auto object-contain"
          />
          <span v-else-if="item.label" class="text-sm font-medium">{{ item.label }}</span>
        </span>
      </slot>
    </div>
  </component>
</template>

<script setup lang="ts">
/**
 * PageLogos.vue displays a row or seamless marquee of partner/provider logos with an
 * optional heading. Callers can pass structured items or custom logo markup via the
 * default slot. Reduced-motion users receive a static wrapped row instead of a marquee.
 */

export interface PageLogoItem {
  src?: string // optional image URL
  alt?: string // accessible alt text for image logos
  label?: string // fallback text label when no image is supplied
}

withDefaults(
  defineProps<{
    as?: string // root HTML element tag
    title?: string // optional heading shown above the logos
    items?: PageLogoItem[] // optional data-driven logo list
    marquee?: boolean // enables seamless horizontal marquee scrolling
    pauseOnHover?: boolean // pauses the marquee while hovered
  }>(),
  {
    as: 'section',
    title: '',
    items: () => [],
    marquee: false,
    pauseOnHover: true,
  },
)
</script>

<style scoped>
.page-logos__marquee {
  position: relative;
  overflow: hidden;
  -webkit-mask-image: linear-gradient(
    to right,
    transparent 0%,
    #000 10%,
    #000 90%,
    transparent 100%
  );
  mask-image: linear-gradient(to right, transparent 0%, #000 10%, #000 90%, transparent 100%);
}

.page-logos__track {
  display: flex;
  width: max-content;
  animation: page-logos-scroll 28s linear infinite;
}

.page-logos__marquee--paused:hover .page-logos__track {
  animation-play-state: paused;
}

.page-logos__group {
  display: flex;
  flex-shrink: 0;
  align-items: center;
  gap: 2.75rem;
  padding-right: 2.75rem;
}

.page-logos__item {
  display: inline-flex;
  flex-shrink: 0;
  align-items: center;
  gap: 0.625rem;
}

@keyframes page-logos-scroll {
  from {
    transform: translate3d(0, 0, 0);
  }
  to {
    transform: translate3d(-50%, 0, 0);
  }
}

@media (prefers-reduced-motion: reduce) {
  .page-logos__track {
    animation: none;
    flex-wrap: wrap;
    width: auto;
    justify-content: center;
  }
  .page-logos__group:nth-child(2) {
    display: none;
  }
}
</style>
