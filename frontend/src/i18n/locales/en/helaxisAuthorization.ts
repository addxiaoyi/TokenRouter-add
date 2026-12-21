// helaxisAuthorization.ts provides English labels for the signed-in HelAxis device-consent page.
// The messages explain group selection, account billing scope, expiry recovery, and the website path for deleting the generated key.
export default {
  title: 'Authorize HelAxis',
  subtitle: 'Choose a group, then confirm HelAxis access',
  invalidRequest: 'This authorization request is unavailable. Return to HelAxis and start again.',
  expiredRequest: 'This authorization request expired. Return to HelAxis and start again.',
  completedRequest:
    'This authorization request was already completed. Return to HelAxis to continue.',
  loadFailed: 'The authorization request could not be loaded. Check your connection and retry.',
  noGroups:
    'Your account has no groups available for this device request, so it cannot be authorized.',
  noChatGroups:
    'Your groups have no chat model that HelAxis can use, so this request cannot be authorized.',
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
    'This group has no supported chat model. Image-only, embedding-only, and empty groups cannot be used by HelAxis.',
  moreModels: '{count} more models',
  scopeNotice:
    "Authorization creates a group API key valid for 30 days. Calls count toward your account under that group's existing prices, multipliers, and limits. Delete the key from your website API Keys page to disconnect HelAxis.",
  approve: 'Confirm group and authorize HelAxis',
  approving: 'Authorizing…',
  approveFailed: 'Authorization did not complete. Retry or return to HelAxis and start again.',
  approved: 'The {group} group is authorized.',
  returnToHelAxis: 'Return to {client} to finish connecting.',
}
