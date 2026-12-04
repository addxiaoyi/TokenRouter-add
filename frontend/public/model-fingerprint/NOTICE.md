# ModelTrace reference engine

Source: https://github.com/xqy2006/ModelTrace

Retrieved on 2026-12-04 from the upstream `main` branch. The files
`fingerprint-core.js`, `challenge-browser.js`, and `unified_bank.json` are
verbatim upstream files. The MIT license is included in `LICENSE`.

The bank identifies itself as `absolute-dominance-v6-bank`, built on
2026-11-25, with 22 candidate labels. These labels describe the upstream
reference set; they do not establish an official model catalogue.

Upstream says GPT samples come from Codex subscriptions and Claude samples
come from OAIPro. System prompts, sampling settings, routing and models absent
from this bank can affect attribution. Upstream specifically warns about
confusing `gpt-6.1-sol` with `gpt-6-astra` and about Claude Code system prompts.

The host application requires three complete answers and presents attribution
as statistical evidence. It does not certify model identity. Reference assets
are served from the application origin; updates require replacing the engine,
challenge generator and bank together.
