// quality.ts provides English assessment, fingerprint, and directory explanations.
// Capability scores and statistical attribution have separate meanings. Text
// discloses reference provenance, direct-request costs, and external credential
// handling before users choose a detector or start an upstream request.
export default {
  title: 'Model checks',
  description: 'Compare model fingerprints, capability records, and external detection tools.',
  sections: 'Assessment methods',
  tabs: {
    fingerprint: 'Model fingerprints',
    tosea: 'ToSea word fingerprints',
    cctest: 'CCTest',
    directory: 'External tools',
    assessment: 'Capability checks',
  },
  methodHints: {
    fingerprint: 'GPT / Claude · Three statistical samples · Analyzed in your browser',
    tosea:
      '11 sample references · Repeated word sampling · Separate cost consent · Exploratory only',
    cctest: 'Claude checks · Third-party service · Separate CCTest authorization required',
    directory: 'Browse other detectors and check their authorization and pricing before use.',
    assessment: 'Browse fixed-suite results. Capability scores and model identity are separate.',
  },
  tosea: {
    title: 'ToSea single-word distributions',
    preparing: 'Loading local algorithms and sample references',
    cancelled: 'Stopped. Completed counts and the latest answer remain visible.',
    description:
      'Collect short answers repeatedly and compare distributions locally. OpenAI Chat Completions only; the key goes only to the model endpoint you confirm.',
    budget: 'Request budget for this run',
    presets: { standard: 'Standard · {count} requests', strict: 'Extended · {count} requests' },
    thinking:
      'Send thinking: disabled explicitly (only for supported endpoints; no automatic adapter detection)',
    cost: 'Up to {count} requests, at most 16 output tokens each: {tokens} output tokens in total.',
    billing:
      'Input, per-request minimums, and reasoning charges follow the selected endpoint. No automatic retries or extra adapter probes. Accepted requests may still be charged after cancellation.',
    coverage:
      'The 11 sample references include DeepSeek-chat, not DeepSeek-V4.1-Flash. Their collection protocol differs from this run. Results are exploratory and cannot certify model identity.',
    consent:
      'I confirm this endpoint, model, and maximum of {count} requests, separately authorize this ToSea run and its usage charges, and agree to send my key to this endpoint.',
    start: 'Start ToSea collection and comparison',
    valid: '{count} valid samples ·',
    noOutput:
      'No answer received. Short answers appear as complete JSON responses, without simulated streaming.',
    results: 'Sample-reference distances (smallest first)',
    protocol:
      'Collection protocols differ. These exploratory distances describe sample similarity, not authenticity probability. Fewer than four comparable cells means insufficient evidence.',
    distance: 'JSD {distance} · {cells} comparable cells',
    assetsFailed:
      'Could not load the local ToSea algorithms or sample references. No model request was sent in this run. You can start again.',
    source: 'ToSea source, MIT license, and CC-BY-4.0 dataset attribution',
  },
  workflow: {
    auto: 'Automatic check',
    manual: 'Paste answers',
    target: 'Choose the target API',
    model: 'Enter a model',
    review: 'Confirm and check',
    modelPlaceholder: 'Enter a complete model ID supported by this key',
    modelHelp: 'Use a model available in the selected key’s group.',
    browseModels: 'Browse models',
    options: 'API settings and reference label',
    details: 'Method, costs, and privacy details',
    samples: 'View the three prompts and raw answers',
    sampleProgress: 'Collected {done} / 3 samples',
    ready: 'Configuration is ready. Confirm the costs to begin.',
    chooseKey: 'Choose an available key first.',
    enterKey: 'Enter the target API key.',
    enterModel: 'Enter the model ID to check.',
    enterURL: 'Enter a valid API URL.',
    consent: 'Accept the cost confirmation to begin.',
    preparing: 'Preparing the local engine and three prompts…',
    noSamples: 'Prompts are not ready. Generate three new prompts.',
    directCost: 'Up to 3 model requests, billed as target API usage.',
    directPrivacy:
      'Answers are analyzed in your browser. Your key goes only to the target API you confirm.',
    reference: 'The reference label compares results; it is separate from the requested model ID.',
    authorization: 'Authorize CCTest',
    enterServiceKey: 'Enter your separate CCTest service key.',
    vendorCost: '1 CCTest credit + target model usage charges',
    vendorPrivacy:
      'After confirmation, the target key is sent to CCTest. Use a temporary key with a spending limit.',
    audit: 'Optional: token audit',
    summary: 'Target, costs and run status',
    notSelected: 'Not selected',
    testedModel: 'Tested model:',
    unknownTotal: 'Total cost depends on the target API. A price estimate is unavailable.',
    siteBilling:
      'Model usage draws from your site balance or subscription under this key’s billing settings.',
    fingerprintNext:
      'Cross-check an independent sample and protocol evidence. You can generate new prompts to repeat the comparison.',
    vendorNext:
      'Compare these findings with independent samples and provider records. Keep the task ID to read this report again.',
    failedNext:
      'Keep the task ID and check its status and credits at CCTest before deciding whether to submit another paid check.',
    stages: {
      idle: 'Ready',
      preparing: 'Preparing prompts and reference bank',
      collecting: 'Collecting independent model answers',
      analyzing: 'Analyzing the three samples locally',
      authorizing: 'Reading the selected personal key',
      connecting: 'Connecting to the target API',
      waiting: 'Connected, waiting for model text',
      streaming: 'Receiving model output',
      buffered: 'Received a complete JSON reply',
      complete: 'Check complete',
      failed: 'Check interrupted. See the error details.',
      cancelled: 'Cancelled. Received text is retained.',
    },
  },
  live: {
    title: 'Run status and model output',
    elapsed: 'Elapsed',
    validated: 'Complete answers',
    samples: 'Inspect sample output',
    question: 'Question {number}',
    output: 'Question {number} · Model text',
    characters: '{count} characters',
    empty:
      'No text received for this question yet. Waiting while the API connects or the model thinks.',
    notice:
      'Text appears as received from the API. Complete JSON replies appear at once. Interrupted text remains inspectable and is excluded from fingerprint analysis.',
    states: {
      queued: 'Queued',
      connecting: 'Connecting',
      waiting: 'Waiting for text',
      streaming: 'Receiving',
      buffered: 'Full reply',
      complete: 'Answer complete',
      failed: 'Interrupted',
      cancelled: 'Cancelled',
    },
  },
  catalog: {
    choose: 'Choose a requestable model',
    search: 'Search display name or full model ID',
    loading: 'Loading this key’s model catalogue…',
    failed: 'Model catalogue could not be loaded. Refresh or enter a model ID manually.',
    empty: 'No configured models were returned. Refresh or enter a model ID manually.',
    available: '{count} configured models. Availability is checked again when requested.',
    refresh: 'Refresh models',
    useManual: 'Enter model ID manually',
    useList: 'Choose from catalogue',
  },
  leave: {
    title: 'Leave this check?',
    tosea:
      'Leaving stops further ToSea requests and clears temporary credentials and samples. Requests already accepted by the endpoint may still be charged.',
    fingerprint:
      'Leaving stops local sampling and analysis and clears temporary credentials and answers. Requests already accepted by the API may still be billed.',
    vendor:
      'This task is unfinished or its submission is uncertain. Leaving stops local reads and clears authorization. CCTest may continue running and charging. Keep any task ID below to recover later.',
    assessment:
      'Leaving stops local progress reads. The server-owned capability assessment continues and can be recovered from the management page.',
    stay: 'Keep working',
    confirm: 'Leave this check',
  },
  cctest: {
    title: 'CCTest official API',
    description:
      'Use CCTest’s Claude checking service for protocol checks, model attribution, and performance observations. CCTest operates this service independently.',
    privacy:
      'Enter a separate CCTest service key, then choose a personal site key or enter an external key. After confirmation, the backend sends both credentials to cctest.ai without storing additional check credentials. CCTest’s retention terms apply; choose a temporary key with a spending limit.',
    costNotice:
      'Each new task consumes 1 CCTest check credit and incurs real usage charges at the target API. Reading an existing task does not create a new check.',
    docs: 'CCTest documentation and account credits',
    loginRequired:
      'Sign in here before entering your own CCTest authorization. Site login and CCTest access are independent.',
    login: 'Sign in',
    serviceKey: 'CCTest service API key',
    separateAuth:
      'Obtain this key from your CCTest account. It is separate from your site login token and the target API key.',
    targetURL: 'Target API URL',
    model: 'Target Claude model ID',
    targetKey: 'Target API key',
    keySource: 'Target key source',
    personalSource: 'My site key',
    manualSource: 'External key',
    personalKey: 'My personal API key',
    chooseKey: 'Choose a target key',
    keyChoice: '{name} · {group} · {status}',
    defaultGroup: 'Default routing',
    keyActive: 'Available',
    keyUnavailable: 'Inactive, expired, or quota exhausted',
    selectedKey: 'Target key: {name}',
    loadingKeys: 'Loading personal keys…',
    keysFailed: 'Personal keys could not be loaded. Refresh to try again.',
    noKeys: 'No personal key is available. Create or enable a key first.',
    refreshKeys: 'Refresh keys',
    manageKeys: 'Manage my keys',
    personalNotice:
      'Only this account’s personal keys appear. The server configures the site URL. Submission sends a key ID; the backend rechecks ownership, status, and quota before retrieving the credential.',
    personalBilling:
      'Target requests consume your site balance or subscription allowance under the selected key’s group, billing mode, and prices. These charges are separate from CCTest check credits.',
    auditOption:
      'Enable token auditing: CCTest documents about 7 additional conversation rounds, increasing target API charges.',
    review: 'Review costs and check',
    submitting: 'Submitting once, please wait…',
    disconnect: 'Disconnect and clear keys',
    remoteContinues:
      'Pausing, disconnecting, or leaving stops local activity only. An accepted CCTest task may continue running and incurring charges.',
    historyChecked: 'I checked CCTest task history; allow fresh input and confirmation',
    taskID: 'CCTest task ID',
    keepTask:
      'Keep this task ID. Refreshing or leaving clears local state; recover later with the same CCTest authorization.',
    progress: 'Check progress',
    outputNotice:
      'CCTest returns task progress and reports, not a model text stream. This page shows its reported progress.',
    polling: 'Reading progress. Hidden pages pause polling and refresh immediately on return.',
    paused: 'Progress reads paused.',
    pause: 'Pause reads',
    resume: 'Resume reads',
    recoverTitle: 'Recover an existing task',
    recoverNotice:
      'Enter your CCTest service key above and a known task ID. This needs no target key and creates no paid check. For uncertain submissions, check CCTest task history first.',
    recover: 'Read existing task',
    confirmTitle: 'Confirm third-party access and costs',
    confirmCost:
      'This submission consumes 1 CCTest check credit and calls the selected model, incurring target API usage charges. CCTest and the target service calculate their own charges; this site adds no detection fee.',
    balanceNotice:
      'This integration has no account-credit query. We cannot verify your CCTest balance or estimate total upstream costs. Check credits and pricing with both services first.',
    consent:
      'I authorize sending the CCTest key, target URL, model, and target key to CCTest through this site, and accept this check’s credit and upstream charges.',
    back: 'Back',
    confirmSubmit: 'Confirm and submit one check',
    result: 'CCTest report',
    resultNotice:
      'This classification comes from CCTest and is a clue for further review. It is not authenticity certification by this site or the model vendor, and scores are not authenticity probabilities.',
    unavailable: 'Not provided',
    taskFailed:
      'CCTest could not complete this task. Check details and credits at CCTest. Raw upstream errors are withheld here to protect credentials.',
    expected: 'Claimed model',
    observed: 'Response model',
    stream: 'Streaming channel',
    nonStream: 'Nonstreaming channel',
    scores: 'Check scores',
    latency: 'Latency',
    ttfb: 'Time to first byte',
    speed: 'Output speed',
    input: 'Input tokens',
    output: 'Output tokens',
    audit: 'Token audit summary',
    auditNotice:
      'Costs and ratios are CCTest report values, not this site’s bill or payment receipt. Refer to CCTest for currency and calculation definitions.',
    cost: 'Reported cost',
    baseline: 'Baseline cost',
    ratio: 'Cost ratio',
    cache: 'Cache hit rate',
    statuses: { pending: 'Pending', running: 'Running', done: 'Completed', error: 'Failed' },
    verdicts: {
      official: 'CCTest: official characteristics',
      official_flawed: 'CCTest: official characteristics with gaps',
      unofficial: 'CCTest: unofficial',
      reversed: 'CCTest: reverse-engineered channel',
      not_claude: 'CCTest: not Claude',
      unknown: 'No recognized CCTest verdict',
    },
    checks: {
      tag_check: 'Model tag',
      stream_structure: 'Streaming structure',
      non_stream: 'Nonstreaming response',
      websearch: 'Web search',
      signature_proto: 'Signature protocol',
      output_config: 'Output configuration',
      server_tool: 'Server tools',
      knowledge: 'Knowledge',
      model_attribution: 'Model attribution',
      doc_recognition: 'Document recognition',
      image_recognition: 'Image recognition',
    },
    errors: {
      CCTEST_KEY_UNAVAILABLE:
        'This personal key is unavailable. Refresh and choose an active key owned by this account with remaining quota.',
      CCTEST_SITE_URL_UNAVAILABLE:
        'A valid public HTTPS API URL has not been configured for this site. Contact an administrator.',
      CCTEST_INVALID_INPUT:
        'Check the separate service key, personal key selection or external settings, model ID, and cost confirmation.',
      CCTEST_AUTH:
        'CCTest rejected the service authorization. Check the key and permissions at CCTest; your site login is unaffected.',
      CCTEST_QUOTA: 'CCTest has insufficient check credits. Review your CCTest account.',
      CCTEST_RATE_LIMIT: 'CCTest is rate limiting requests. Try manually later.',
      CCTEST_REJECTED: 'CCTest rejected this request. Check the parameters or task permissions.',
      CCTEST_INVALID_REPORT:
        'CCTest returned an unrecognized report format. Read the existing task again later.',
      CCTEST_SUBMISSION_UNKNOWN:
        'Submission outcome is unknown. CCTest may have accepted it and consumed a credit. Further submission is blocked until you check CCTest task history. Recover with the task ID when available.',
      CCTEST_READ_FAILED:
        'Progress could not be read. Polling has paused; keep the task ID and resume reads instead of creating another check.',
      CCTEST_LOGIN_REQUIRED:
        'Your site session has expired. Sign in again and recover using the task ID.',
    },
  },
  fingerprint: {
    title: 'Three-prompt fingerprint comparison',
    explanation:
      'Compare statistical preferences in generated integers with a reference bank. Fingerprints provide attribution evidence; they cannot establish model authenticity alone.',
    provenance:
      'The engine is MIT-licensed ModelTrace v6. Upstream reports GPT samples from Codex subscriptions and Claude samples from third-party OAIPro. Reference labels and provenance follow that project.',
    license: 'Source and license',
    mode: 'Sample collection',
    manual: 'Paste answers for local browser analysis',
    api: 'Direct browser API requests',
    reference: 'Claimed model (optional reference label)',
    referenceResult: 'Claimed model:',
    noReference: 'Unlisted model or no claimed-label comparison',
    referenceNotice:
      'The bank contains {count} GPT / Claude reference labels. Unlisted models, system prompts, reasoning settings, and mixed routing can affect results. These labels are not official model certifications.',
    coverageNotice:
      'This three-prompt bank covers GPT / Claude only, with no DeepSeek, Gemini, or Qwen references. Collection is possible but cannot verify those models, and requests are still charged. See External tools for other open-source approaches.',
    bankBuilt: 'Reference bank built: {time}',
    regenerate: 'Generate three new prompts',
    instructions:
      'Send each prompt to a fresh conversation with the same model and settings. Disable tools and search. Paste each complete answer with the exact requested integer count. Manual answers are analyzed locally.',
    protocol: 'API protocol',
    requestModel: 'Requested model ID',
    personalNotice:
      'Use a personal key from this account with the site-configured API URL. After consent, the key is retrieved temporarily for three requests, charged to its balance or subscription under its group and billing mode. The key is not sent to external detection sites.',
    privacy:
      'The browser sends check requests directly to the selected API. Temporary credentials are cleared on completion or exit. The site stores no additional check key and uses no external detection proxy. Streamed text and complete JSON replies are supported; paste answers manually if CORS blocks access.',
    cost: 'Up to 3 sequential upstream requests, each with a 90-second deadline and requested maximum of 4096 output tokens. The endpoint sets prices and reasoning charges. There are no automatic retries; cancellation may still incur upstream charges.',
    destination: 'Request destination:',
    consent:
      'I confirm this endpoint and model, consent to sending it my key and three prompts, and accept its upstream charges.',
    request: 'Collect and analyze directly',
    progress: 'Received {done} / 3 answers',
    working: 'Processing. Current parameters are fixed for this run.',
    cancel: 'Stop this run',
    cancelled:
      'Stopped. Received answers remain visible. The endpoint may still charge for requests already accepted.',
    challenge: 'Prompt {number} · {count} integers',
    copy: 'Copy prompt',
    viewPrompt: 'Read the complete prompt',
    answer: 'Complete answer for prompt {number}',
    paste:
      'Paste the original model output. Do not edit, pad, or generate random numbers yourself.',
    analyze: 'Analyze these three answers locally',
    retryAnalysis: 'Retry local analysis without model requests',
    verdicts: {
      uncertain: 'Insufficient evidence; attribution rejected',
      attributed: 'Reference-bank attribution',
      consistent: 'Consistent with the selected reference label',
      different: 'Different reference label; cross-check the result',
    },
    resultNotice:
      'Weights belong to this algorithm and reference bank, not authenticity accuracy. Nearby versions can be confused and third-party references can be biased. Check independent samples, protocol evidence, and provider records.',
    unknown: 'Outside-library weight: {value}',
    candidates: 'Top 5 reference labels and algorithm weights',
    errors: {
      engineFailed:
        'Could not load the local engine or reference bank. Generate the prompts again.',
      workerUnavailable:
        'The browser could not start the local analysis worker. Check browser security restrictions or use a browser supporting module workers.',
      challengeFailed:
        'The reference bank loaded, but prompt generation failed. Generate the prompts again or try another browser.',
      analysisFailed:
        'Local analysis failed. Your answers remain available for another analysis attempt. This says nothing about model authenticity.',
      personalKeyReadFailed:
        'Could not read the personal key. Check your login and key permissions. No model request was sent in this run.',
      requestFailed:
        'The model request did not complete. Received answers remain available. Check the endpoint and login; accepted requests may still be charged.',
      engineTimeout: 'Local analysis timed out. Retry the analysis.',
      incompleteSamples:
        'Insufficient evidence: provide three complete integer sequences, each with exactly its requested count.',
      duplicateSamples:
        'Some answers contain duplicate sequences. Collect an independent answer to each prompt.',
      invalidEndpoint:
        'Use an HTTPS endpoint (HTTP is allowed on loopback) without embedded credentials, query parameters, or fragments.',
      missingConfig: 'Enter an API key and requested model ID.',
      personalKeyUnavailable:
        'This personal key is unavailable. Refresh and choose an active key owned by this account.',
      invalidReply:
        'The endpoint did not return complete JSON text. Model identity cannot be assessed.',
      incompleteReply:
        'The endpoint returned truncated, refused, or non-text output. Model identity cannot be assessed.',
      requestTimeout:
        'The request exceeded 90 seconds. This timeout says nothing about model authenticity.',
      networkFailed:
        'The browser could not reach the endpoint. Check CORS, connectivity, or redirects, or use manual mode. This failure says nothing about authenticity.',
      http: 'The upstream returned HTTP {status}. Check credit, permissions, or rate limits before another run.',
    },
    directory: {
      title: 'External tools · {count} destinations',
      notice:
        'This search covers the listed destinations, not every changing website. Links open external sites or source repositories. Our automatic collection uses the direct feature above and never distributes your key to this directory.',
      disclosure:
        'Reviewed on 2026-12-04. A primary-page review checks operator claims, not accuracy or privacy. Directory leads still need their original terms, prices, and APIs checked. Several sites may share one engine, so agreement is not an independent vote.',
      source: 'Additional discovery directory: GetTokens365',
      search: 'Search sites, tools, or domains',
      filter: 'Filter integration method',
      empty: 'No matching tools.',
      visit: 'Open site or source',
      apiDocs: 'API documentation',
      modes: {
        all: 'All destinations',
        manual: 'Manual comparison supported',
        direct: 'Browser direct requests',
        hosted: 'Operator-hosted detection',
        source: 'Open-source project',
        listed: 'Directory lead; method unverified',
      },
      reviews: {
        search: 'Search result; original details unverified',
        primary: 'Primary-page documentation reviewed',
        directory: 'Directory lead; original capabilities unverified',
      },
      notes: {
        accessLimited:
          'Site protection blocked inspection. API access, fees, and privacy rules remain unverified. Automatic calls are not enabled.',
        reference:
          'Its MIT-licensed engine and reference bank are hosted locally here, including outside-library rejection.',
        sampleReferences:
          'The separate ToSea tab uses this MIT library with 11 sample references, including DeepSeek-chat, not DeepSeek-V4.1-Flash. Each run requires separate consent for up to 200 or 640 short requests. Sample and collection protocols differ; distances are exploratory.',
        privateReferences:
          'MIT Python toolkit with public collection, training, and detection code. Its production online question bank and reference fingerprints are private. Self-hosting requires trusted references. This site has no integration and forwards no keys to it.',
        paidApi:
          'The official paid API is available in the CCTest tab. It needs a separate service key, credits, and confirmation for each check; the target key is sent to CCTest through this site.',
        thirdPartyKey:
          'Automatic mode may send the tested key to this site or its proxy. Check privacy terms and use a temporary key with a spending limit.',
        retainedKey:
          'The directory reports database retention of endpoint URLs and keys for troubleshooting. Confirm retention rules on the original site before use.',
        localOnly:
          'The site documents manual or direct browser requests, with manual mode when CORS blocks access.',
      },
    },
  },
  explanation:
    'Eight fixed questions cover arithmetic, logic, code, and instruction following. Scores describe only this suite. Network failures and truncated responses are not wrong answers; incomplete suites receive no score.',
  search: 'Search model or public label',
  refresh: 'Refresh',
  manage: 'Manage assessments',
  newTest: 'New assessment',
  provider: 'Provider',
  model: 'Model',
  label: 'Public label (optional)',
  costNotice:
    'Each assessment makes up to 8 real upstream requests, with 60 seconds and a requested limit of 1024 output tokens per question. Costs enter system usage records. One assessment runs at a time; failures are not automatically retried.',
  noTargets:
    'No eligible API-key text models. Configure provider model lists and native text protocols first.',
  start: 'Start assessment',
  starting: 'Submitting…',
  queued: 'Queued',
  running: 'Running',
  complete: 'Complete',
  incomplete: 'Incomplete',
  progress: 'Processed {done} / {total} questions',
  details: 'View question results',
  empty: 'No assessment results',
  delta: 'Change: {value} points',
  retest: 'Score declined; consider a retest',
  pass: 'Passed',
  fail: 'Incorrect',
  error: 'Request incomplete',
  detailNote:
    'Only question outcomes and duration are public. Provider credentials and raw answers remain private.',
  baseline: 'Comparison baseline: {time}',
  loadFailed: 'Could not load assessments. Retry the request.',
  progressFailed: 'Could not read progress. Retrying.',
  startFailed:
    'Could not submit the assessment. Another job may be running or configuration changed. Refresh and retry.',
}
