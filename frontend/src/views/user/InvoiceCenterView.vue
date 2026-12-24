<script setup lang="ts">
import AppLayout from '@/components/layout/AppLayout.vue'
import { useAuthStore } from '@/stores/auth'
import InvoicePluginPage from './InvoicePluginPage.vue'

// InvoiceCenterView.vue hosts the order selector at the signed-in billing route.
// Plugin routes supply their own shell. Both entry points render the same list
// and mount the buyer form only after a customer selects an order.

// The account key resets pagination, selected order and buyer details together
// if the authenticated customer changes while the billing route stays mounted.
const auth = useAuthStore()
</script>

<template>
  <AppLayout :hide-page-heading="true">
    <InvoicePluginPage :key="auth.user?.id" />
  </AppLayout>
</template>
