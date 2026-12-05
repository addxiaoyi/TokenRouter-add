// partnerPurchase.ts names wallet subscription actions and purchase outcomes.
// Confirmation uses the host wallet symbol and the plugin's decimal debit amount;
// failed presentation refreshes are reported separately from an unsuccessful purchase.

export default {
  title: 'Subscriptions',
  description:
    'Buy a subscription with your balance. Review the amount before confirming the debit.',
  period: 'Subscription period',
  monthly: 'Monthly',
  annual: 'Annual',
  current: 'Current tier',
  days: '/ {days} days',
  buy: 'Buy now',
  renew: 'Renew (queues)',
  resume: 'Resume purchase',
  empty: 'No subscription plans are available for this period.',
  generalQuota: 'General quota ${amount}/month',
  exclusiveQuota: 'Exclusive quota ${amount} (monthly usable ${monthly})',
  concurrencyLimit: 'Concurrency limit {count}',
  failover: 'Exclusive lines with automatic failover',
  freeGroup: 'Free group included at no charge',
  balance: 'Your balance',
  subscriptions: 'My subscriptions',
  noSubscriptions: 'No subscriptions yet.',
  until: 'Expires {date}',
  history: 'My purchases',
  noHistory: 'No purchase records yet.',
  historyFailed: 'Purchase history could not refresh. Try refreshing the page.',
  refreshFailed: 'Account details could not refresh. Completed purchases remain saved.',
  confirmTitle: 'Confirm subscription purchase',
  confirmMessage:
    'Buy {name} for {days} days? This deducts {amount} from your balance. Renewals queue after the current subscription.',
  confirm: 'Confirm balance payment',
  success: 'Subscription purchase saved.',
  insufficient: 'Your balance is insufficient for this subscription.',
  failed:
    'The purchase outcome could not be confirmed. Resume the purchase to check the original transaction.',
  status: {
    completed: 'Completed',
    pending: 'Pending',
    void: 'Failed',
    active: 'Active',
    queued: 'Queued',
    expired: 'Expired',
  },
}
