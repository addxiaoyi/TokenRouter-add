# ToSea single-word fingerprint integration

- Source: https://github.com/ToseaAI/llm-fingerprint-detector (package version 0.1.0, retrieved 2026-12-07).
- Code license: MIT, retained in `LICENSE`.
- `battery.js`, `constants.js`, `normalizer.js`, `stats.js`, and `verdict.js` are TypeScript-transpiled upstream modules. Adjacent declarations retain their upstream types. This integration uses its own bounded browser transport instead of upstream retries and reasoning-adapter discovery.
- `references.json` is the upstream `data/reference-fingerprints.sample.json`, attributed to Tomáš Bruckner, “Single-token output distributions as behavioral fingerprints of large language models,” DOI https://doi.org/10.5281/zenodo.21278557, CC-BY-4.0 (https://creativecommons.org/licenses/by/4.0/). Upstream reconstructed counts from published distributions and normalized answer labels; this integration retains that file unchanged.
- The sample protocol is `bruckner-zenodo-2026`, while browser collection uses the package's `one-token/v1` battery. Results are indicative, with protocol mismatch displayed. Sample distances are not model authenticity probabilities or vendor certifications.
- Eleven model references include `deepseek/deepseek-chat`, not DeepSeek-V4.1-Flash. Trusted same-model references require a separately verified endpoint and the same sampling protocol and settings.
- Standard sampling uses 8 cells × 25 = 200 requests. Extended sampling explicitly uses 16 cells × 40 = 640 requests, rather than the upstream strict preset's 25 samples per cell. Each request asks for at most 16 output tokens; adapter probes, automatic retries, and higher-token reasoning fallbacks are disabled.
