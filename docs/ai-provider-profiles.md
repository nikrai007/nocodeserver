# Provider profiles, discovery and activation

Requested: resolve disabled installation, multiple saved provider/model profiles, model discovery, independent chat selection, live Assist/Auto and UI validation. Current blocker: Docker socket denied and Go unavailable. Full Auto is not implemented; approved fixed diagnostics must not be relabeled as unrestricted Auto.

Implementation: keep legacy default provider for compatibility, add encrypted named profiles in the same DB, select profiles per chat (never globally switch another chat), normalize base URLs, fetch model lists via existing public-only/no-redirect provider transport. No provider secret in logs, docs or browser persistence. Existing default provider remains the profile for diagnostic plans and App Studio until those workflows gain their own selector.

Validation follow-up: add discovery/profile regression coverage; fix profile-switch request races and malformed chat-context JSON tag. Keep backend authentication enforcement intact. Hosted identity/ownership and admin logging controls are a subsequent phase, not claimed implemented.

AI availability defaults on unless explicitly disabled with NOCODE_AI_ENABLED=0. Authentication remains required; missing authentication is reported separately from administrator disablement. The standalone secure Compose is a single-owner development deployment, NOT the future OTP/multi-user solution. Existing environment files containing 0 still override defaults.
