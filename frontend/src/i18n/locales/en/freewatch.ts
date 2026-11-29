// freewatch.ts supplies English labels for timed Free-group observations and
// their collection status. Daily availability uses the plugin's complete counters,
// while recent probe labels explain the response's shorter history and distinguish
// expired observations from currently successful or failed requests.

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
  enabled: 'Scheduled monitoring on, every {minutes} minutes',
  disabled: 'Scheduled monitoring off',
  running: 'Probing now. Results update automatically.',
  lastRound: 'Last successful model discovery:',
  collectionError: 'Collection error:',
  freshnessHint:
    'Expired observations await an update and count toward neither current success nor failure.',
  empty: 'Waiting for the first model discovery.',
  never: 'Not checked yet',
  noMeasurement: 'N/A',
  noSamples: 'No samples',
  latency: 'Latency',
  availability: '24-hour availability',
  samples: '{ok} / {total} probes passed',
  recent: 'Recent probes · up to 48, within the last 24 hours',
  noRecent: 'No probes in the last 24 hours',
  lastChecked: 'Last checked',
}
