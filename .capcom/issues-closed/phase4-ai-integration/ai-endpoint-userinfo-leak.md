---
title: ai.endpoint with userinfo can leak a password into config errors
status: done
type: bug
priority: 3
plan: 2026-12-11 - 01 - ai-engine-plan
created: 2026-12-11T09:34:20Z
closed: 2026-12-11T12:54:08Z
reason: validateEndpoint refuses userinfo; config errors quote the endpoint with userinfo redacted; tests in internal/config/config_test.go TestLoad_AI
---

internal/config/config.go:295 validateEndpoint accepts an ai.endpoint carrying userinfo (`http://user:pw@host`), and internal/config/config.go:263 validateAI echoes the endpoint verbatim in its error (`ai.endpoint %q: ...`). A password written into the URL can therefore end up in config error text and logs. Deferred out of the ai-engine plan run (2026-12-11, item 1).

## Why

Secrets in a URL should never be echoed into error output; the api key already has its own api_key_env route.

## Acceptance

- An ai.endpoint with userinfo is either refused at config load or never echoed with its password in any error text
- A test in internal/config covers it
