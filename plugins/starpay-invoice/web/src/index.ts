import { definePlugin } from '@tokenflux/tokenrouter-plugin-sdk'
import InvoiceCenterPage from './InvoiceCenterPage.vue'

// index.ts registers the manifest's user page for synchronous host discovery.
// The host maps this declaration to its authenticated order selection component.
definePlugin({ pages: { orders: InvoiceCenterPage } })
