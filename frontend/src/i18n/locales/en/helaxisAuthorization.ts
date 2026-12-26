// helaxisAuthorization.ts provides English labels for the signed-in device-consent page (helAxis, Magpie, OpenCode).
// The messages explain group selection, account billing scope, expiry recovery, and the website path for deleting the generated key.
export default {
  pageTitle: 'Device authorization',
  title: 'Authorize {client}',
  subtitle: 'Choose a group, then confirm {client} access',
  clientFallback: 'your client',
  invalidRequest: 'This authorization request is unavailable. Return to {client} and start again.',
  expiredRequest: 'This authorization request expired. Return to {client} and start again.',
  completedRequest:
    'This authorization request was already completed. Return to {client} to continue.',
  loadFailed: 'The authorization request could not be loaded. Check your connection and retry.',
  noGroups:
    'Your account has no groups available for this device request, so it cannot be authorized.',
  noChatGroups:
    'Your groups have no chat model that {client} can use, so this request cannot be authorized.',
  requestedBy: '{client} is requesting access to the TokenRouter gateway.',
  expiresAt: 'Request expires {date}',
  chooseGroup: 'Choose an access group',
  groupRate: 'Billing multiplier {rate}x',
  billingNotice: "Calls use this group's prices and account limits.",
  routingOnlyNotice:
    'This routing group settles against its landed billing group. Actual charges follow the call and account policy.',
  availableModels: 'Available models · {count}',
  modelsNotListed: 'Models in this group follow the gateway policy.',
  noChatModels:
    'This group has no supported chat model. Image-only, embedding-only, and empty groups cannot be used by {client}.',
  moreModels: '{count} more models',
  accountScope: 'Authorize this website account',
  accountScopeDescription:
    'This desktop can use all {count} groups currently available to your account. It can stay connected while no groups are available and refresh when access returns.',
  accountNoGroups:
    'No groups are currently available. You can still connect this desktop and refresh its catalogue when access returns.',
  accountApproved: 'The HelAxis account is authorized for this website account.',
  permanentGrant:
    'This desktop grant stays active until you revoke it or your account loses the required group permission.',
  approveAccount: 'Authorize all current groups for {client}',
  accountScopeNotice:
    '{client} receives permanent account access. Group permissions refresh on every gateway request.',
  scopeNotice:
    "{client} can use the selected group for {days} days. Calls follow that group's current prices, multipliers, and account limits.",
  approve: 'Confirm group and authorize {client}',
  approving: 'Authorizing…',
  approveFailed: 'Authorization did not complete. Retry or return to {client} and start again.',
  approved: 'The {group} group is authorized.',
  returnToClient: 'Return to {client} to finish connecting.',
}
