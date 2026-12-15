# ADR 051 — Account sign-in and offline polishing fallback

## Status

Accepted for the desktop adapter. This amends [ADR 022](022-cloud-polishing.md), [ADR 027](027-speech-polish-settings.md) and [ADR 040](040-onboarding-account-polish-translation.md). Live provider and native acceptance remain open.

## Decision

Offer ChatGPT plans and DeepSeek Platform accounts together under **Accounts & subscriptions**. DeepSeek Platform can bill the account balance. Keep the existing DeepSeek API key as an independent connection. Never infer permission to send text from a stored credential. Cloud polishing still requires explicit selection.

Use the [DeepSeek Harness account protocol](https://github.com/deepseek-ai/deepseek-harness/blob/5cbf6b8d614020bb10f4c1343b0f26c61a40767f/packages/account/deepseek-account/src/index.ts) and its [wire definitions](https://github.com/deepseek-ai/deepseek-harness/blob/5cbf6b8d614020bb10f4c1343b0f26c61a40767f/packages/account/deepseek-account/src/protocol.ts). This is a provider-specific PKCE flow. Third-party availability and billing terms need verification before release. Arion identifies itself, opens the system browser and keeps the grant in the OS credential store. Importing cookies or another client's session would bypass this choice.

The [account catalog](https://github.com/deepseek-ai/deepseek-harness/blob/5cbf6b8d614020bb10f4c1343b0f26c61a40767f/packages/llm/llm-deepseek-account/README.md) and [Messages transport](https://github.com/deepseek-ai/deepseek-harness/blob/5cbf6b8d614020bb10f4c1343b0f26c61a40767f/packages/llm/llm-deepseek/README.md) have different path prefixes. Arion selects the Messages wire format for completions alone with the pinned Republic version. The browser, OS storage, download consent and routing policy stay in Arion.

[CLD-04](../../specs/009-contextual-rewrite.md#cloud-polishing) bounds both attempts. A connection failure can start an installed local worker on demand. The original request, cancellation, local validation and single editor commit remain under the same coordinator. Local startup may consume the remaining budget. Users can download the backup without switching engines. Automatically downloading weights during an outage would violate LRW-07.

## Speech recognition research

[PRV-01](../../specs/005-privacy.md) still keeps audio local. Neither sign-in authorizes audio uploads. The following evidence covers client implementations only.

| Client | Observed transcription request |
| --- | --- |
| [DeepSeek Harness](https://github.com/deepseek-ai/deepseek-harness/blob/5cbf6b8d614020bb10f4c1343b0f26c61a40767f/packages/experimental/speech-to-text-deepseek/README.md) | `POST https://api.deepseek.com/v1/tools/asr` with an account grant or API key and one multipart `file`. The reference adapter accepts a complete WAV and caps it at 8 MiB and 120 seconds. |
| [OpenAI Codex client test](https://github.com/openai/codex/blob/74d685f14c11ba00b6e2b53e727348cf23be168d/codex-rs/backend-client/src/client_request_tests.rs) | `POST https://chatgpt.com/backend-api/transcribe` with bearer authorization, one multipart `file` and a JSON `text` response. The route sits outside the Codex Responses prefix. |

Any future remote finalizer needs a separate audio consent decision, verified account entitlements and native tests. Keep streaming previews local, hold the final recording in memory only, bind one authorized destination and reject redirects. A cancelled session must discard late transcription. A network failure should retain the local final transcript without a second editor commit.
