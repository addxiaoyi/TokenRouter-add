// freewatch.ts supplies English labels for timed Free-group observations and
// their collection status. Daily availability uses the plugin's complete counters,
// while recent probe labels explain the response's shorter history and distinguish
// expired observations from currently successful or failed requests. Collection
// labels separate an active round from scheduled waiting and discovery failures.

export default {
  title: 'Free group watch',
  description: 'Per-model probe results, response speed, and availability over the last 24 hours.',
  loadFailed: 'Refresh failed. Please try again. Previous observations remain visible.',
  up: 'Probe passed',
  down: 'Probe failed',
  waiting: 'Awaiting update',
  stale: 'Out of date',
  unknown: 'No data',
  models: 'Models watched',
  chat: 'Chat model',
  image: 'Image model',
  enabled: 'Probe interval: every {minutes} minutes',
  disabled: 'Scheduled monitoring off',
  running: 'Probing now',
  waitingRound: 'Waiting for the next round',
  collectionFailed: 'Collection issue',
  scheduleHints: {
    running: 'The collector is running. Results update automatically when the round completes.',
    waitingRound:
      'Waiting for the server schedule. This page refreshes every minute; collection continues after you leave.',
    collectionFailed:
      'Model discovery failed or no new round has started for over {minutes} minutes. Check the collector.',
    disabled: 'Scheduled collection is off. Saved probe results remain visible.',
  },
  lastRound: 'Last successful model discovery:',
  collectionError: 'Collection error:',
  freshnessHint:
    'Expired observations await an update and count toward neither current success nor failure.',
  empty: 'Waiting for the first model discovery.',
  never: 'Not checked yet',
  noMeasurement: 'N/A',
  noSamples: 'No samples',
  latency: 'Latency',
  requestThroughput: 'Request throughput',
  speedHint:
    'Request throughput uses recorded output tokens divided by the full request duration. Observed delivery rate includes the first output batch and describes content arrivals; generation speed requires independent upstream timing.',
  performanceFailed: 'Original performance records could not be loaded. Speeds are unavailable.',
  buffered: 'Single-batch / buffered output',
  streaming: 'Streamed output',
  unmeasured: 'No matching performance record',
  outputUnknown: 'Output mode unrecorded',
  deliverySpeed: 'Observed delivery rate',
  generationUnavailable: 'Generation speed unmeasured',
  availability: '24-hour availability',
  samples: '{ok} / {total} probes passed',
  recent: 'Recent probes · up to 48, within the last 24 hours',
  noRecent: 'No probes in the last 24 hours',
  lastChecked: 'Last checked',
}
