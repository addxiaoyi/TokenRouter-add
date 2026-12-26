// helaxisAccount.ts labels account-level desktop grants, quota, and revocation
// feedback in English. Signed-in users inspect connected devices and remove each
// device credential independently through the shared account management page.
export default {
  title: 'HelAxis account access',
  description:
    'Review connected desktop devices, revoke one device, and view current account funding.',
  loadFailed: 'Account access could not be loaded. Check your connection and retry.',
  balance: 'Account balance',
  activeSubscriptions: 'Active subscriptions',
  subscriptionRemaining: '{amount} {unit} remaining · expires {date}',
  devices: 'Authorized desktop devices',
  empty: 'No desktop devices are authorized.',
  statusCreated: '{status} · connected {date}',
  permanent: 'No expiry. Active until revoked or account permissions change.',
  expiresAt: 'Expires {date}',
  lastUsed: 'Last used {date}',
  revoke: 'Revoke',
  confirmRevokeTitle: 'Revoke desktop access',
  confirmRevoke: 'Remove {device}? That desktop will lose account access immediately.',
  revoking: 'Revoking…',
  revoked: 'Revoked access for {device}.',
  revokeFailed: 'This device could not be revoked. Retry or refresh the page.',
}
