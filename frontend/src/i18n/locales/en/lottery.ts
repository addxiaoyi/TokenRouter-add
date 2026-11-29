// lottery.ts supplies English copy for the installed lottery's wheel presentation.
// Amounts, award names, selection probabilities, and eligibility come from the
// plugin response, while these messages explain actions, read failures, pending
// submissions, and the receipt already settled by the server.

export default {
  title: 'Lucky wheel',
  description: 'Give the wheel a spin. Prizes go straight to your wallet.',
  balance: 'My balance',
  price: 'Per spin',
  pool: 'Prize pool remaining',
  today: 'Spins today',
  freeDraws: 'Free spins',
  wheelTitle: 'Take a spin',
  wheelDescription: 'Press the center of the wheel to start.',
  spin: 'Spin the wheel',
  spinAgain: 'Spin again',
  spinning: 'Spinning',
  resuming: 'Checking',
  resume: 'Confirm previous draw',
  paidHint: '{price} will be deducted from your balance',
  freeHint: 'This spin uses one free entry',
  pendingHint: 'Your last draw awaits settlement. Confirm it to resume the original order.',
  prizes: 'Prizes and odds',
  probabilityHint:
    'Sector areas match the actual odds. Numbers on smaller sectors match the prize list.',
  probability: 'Chance to win',
  result: 'Your draw result',
  won: 'You won {prize}',
  credited: '{amount} has been credited to your wallet',
  noWin: 'Thanks for playing',
  noWinHint: 'No prize this time. Try your luck again.',
  history: 'My draw history',
  historyEmpty: 'No draws yet. Give the wheel a spin.',
  historyFailed: 'Could not load draw history. Refresh to try again.',
  free: 'Free',
  paid: 'Paid spin',
  pending: 'Awaiting settlement',
  settled: 'Settled',
  loadFailed: 'Could not load the lottery. Refresh to try again.',
  drawUncertain:
    'Your draw is unconfirmed. Press Confirm previous draw to resume the original order.',
  payoutBlocked:
    'The plugin wallet limit blocked this draw. Ask an administrator to review credit and debit limits, then refresh and confirm the original order.',
  rateLimited: 'Too many requests. Wait a moment before confirming this draw again.',
  accountFailed: 'Your draw is complete. Refresh the page to update your wallet balance.',
  dailyLimit: 'You have used all your spins today. Come back tomorrow.',
  poolEmpty: 'Today’s prize pool is empty. Come back tomorrow.',
  insufficientBalance: 'Top up your balance to spin the wheel.',
  noPrizes: 'Prizes are not configured yet. Please check back later.',
  unavailable: 'Loading lottery information.',
  unmatched: 'Your draw is confirmed. See the result and history below.',
  unlimited: 'Unlimited',
}
