<template>
  <section class="invoice-center card p-4 sm:p-6">
    <h1 class="text-xl font-semibold">{{ t('title') }}</h1>
    <p class="mt-2 text-sm text-gray-600 dark:text-dark-300">{{ t('description') }}</p>
  </section>
</template>

<script setup lang="ts">
import { useMessages } from '@tokenflux/tokenrouter-plugin-sdk'

const t = useMessages({
  en: { title: 'Order invoicing', description: 'Choose an eligible completed order to request an electronic invoice.' },
  zh: { title: '订单开票', description: '选择符合条件的已完成订单，填写购方信息申请电子发票。' },
})
</script>
