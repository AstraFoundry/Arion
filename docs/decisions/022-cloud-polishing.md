# ADR 022: Optional cloud polishing through Republic

## Status

Accepted (product decision), amended by [ADR 024](024-shared-polishing-pipeline.md) for shared stages and enabled context transmission. The original context exclusion and single-call recipe below are superseded. Amended again so each provider keeps its own credential: one provider is active, and switching providers does not delete the others. Amends PRV-01 of [005](../../specs/005-privacy.md) and adds the cloud engine to [009](../../specs/009-contextual-rewrite.md#cloud-polishing). Extends [ADR 011](011-live-local-rewriting.md); [ADR 013](013-rewrite-context-on-device.md) is amended by ADR 024 for explicitly enabled cloud context.

[ADR 051](051-account-polishing-fallback.md) amends account choices, setup for restored connections and recovery after a connection failure.

## Context

Local polishing needs the bundled GGUF runtime, which at the time of this decision shipped only on macOS on Apple silicon ([ADR 018](018-staged-gguf-rewriting.md)); Windows x64 local GGUF rewriting was subsequently adopted in [ADR 025](025-windows-local-polishing.md). People who already pay for ChatGPT or hold a provider API key asked to polish with that model instead, during onboarding or in Settings, while keeping the local model as a choice.

[Republic](https://github.com/AstraFoundry/republic) is AstraFoundry's Go provider library: one chat interface over OpenAI, Anthropic, Google, DeepSeek, OpenRouter and the ChatGPT Codex backend, with Codex OAuth token refresh. It stops at providers and starts nothing on its own.

## Decision

- **Engine choice.** Polishing has an engine preference, `local` (default) or `cloud` (`Preferences.PolishEngine`). Choosing the cloud is explicit and visible on the polish card ("Runs on"); nothing is routed to the cloud otherwise. The cloud engine makes polishing available where the local runtime is not shipped.
- **One active provider, one credential per provider.** The user connects ChatGPT (sign-in), an API key for OpenAI, Anthropic, Google Gemini, DeepSeek, OpenRouter, or TrustedRouter, or a base URL plus an API key for an OpenAI-compatible or Anthropic-compatible endpoint (`openai-compatible`, `anthropic-compatible`). Each provider has its own OS credential item (service `Arion`, account `cloud-polish/<provider>`): the API key, or the ChatGPT refresh token with its account ID and email, plus the model last chosen for that provider. A compatible item also stores `baseUrl`. Account `cloud-polish` stores only `{"provider":"<id>"}`, the provider polishing uses. Connecting or returning to a provider makes it active and leaves every other provider's item in place. A key is not written until that provider lists models with it. The compatible address must be `http` or `https`; Arion passes it to Republic as `APIBase` on the `openai` (chat completions) or `anthropic` provider. A fixed provider does not take a base URL. ChatGPT access tokens stay in memory; a rotated refresh token is written back to the ChatGPT item. Disconnect deletes only the active provider's item and the pointer. A build that stored the whole credential in `cloud-polish` is copied to `cloud-polish/<provider>` on load, and that account becomes the pointer.
- **ChatGPT sign-in.** An in-app OAuth authorization code flow with PKCE against `auth.openai.com`, using the public client the Codex CLI registers (the one Republic refreshes). Its redirect URI is fixed to `http://localhost:1455/auth/callback`, so the loopback listener takes port 1455 on `127.0.0.1`; a busy port is an explicit failure. The account must carry a ChatGPT account ID. Requests go to the Codex backend with `originator: arion` and `store: false`.
- **API keys** are checked by listing the provider's models before they are stored; a refused key is not stored. TrustedRouter lists its models without a key, so its key is checked with `GET /key` first and is not sent with the model list.
- **Model choice.** The user chooses among the models the connected provider lists (`Preferences.CloudModel`). ChatGPT models come from the Codex backend's model list, which Republic leaves unsupported; Arion supplies that listing through a Republic provider spec.
- **Payload.** Only the final rule-corrected text after stop, its scene and the recalled vocabulary terms (at most eight, as for the local model), inside the shipped `live` prompt as chat turns. No audio, no text around the cursor, no window text, no dictation history, no app or site identity. Context switches hide while the cloud engine is chosen, and the target adapter does not read field or window text for it.
- **Final only.** No live previews: one request per dictation, bounded by a 15 s timeout. Local polishing uses the same timing ([ADR 023](023-final-only-polishing.md)). The result passes `domain.ValidateRewriteDelivery` like any local proposal; failures, refusals and timeouts deliver the local cleanup with an explicit outcome (LRW-08).

## Consequences

- Dictated text leaves the device when, and only when, the user chose the cloud engine and connected a provider. The provider's own retention and terms apply; Arion sets `store: false` where the protocol has it.
- Recognition, rules, scene choice, cleanup and validation stay local; offline dictation is unchanged. Without a connection or a model, a cloud session records `unavailable` and inserts the local cleanup.
- Windows users can polish without a local runtime.
- The ChatGPT flow depends on OpenAI's Codex client registration and backend, which are not a published API; a change there surfaces as a sign-in or model-list failure, not a fallback. The model-list `client_version` is a fixed value Arion sends.
- Credential items on Windows are limited to 2,560 bytes, which is why the access token is not stored. One item per provider keeps a refresh token and an API key from sharing that limit.
- Cloud output has not been evaluated against the local benchmark; no quality or latency claim is made.

## Alternatives considered

- **Running `codex login` in a terminal** (Republic's `LoginCodex`): needs the CLI installed and a terminal; not a desktop flow.
- **Reading `~/.codex/auth.json`:** couples Arion to another tool's file and its sign-out; rejected.
- **Live previews in the cloud:** one request per pause multiplies traffic and cost and sends partial speech; rejected for now.
- **Sending context to the cloud** (as Typeless does): ADR 013 keeps context on the device; rejected.
- **One JSON document for every provider's key.** A single `cloud-polish` item would stay under the old account name, but a failed write could replace every key, and the keys plus a ChatGPT refresh token can approach the Windows 2,560-byte item limit. Separate items avoid that.

## References

- [Cloud polishing](../project/cloud-polishing.md) — call surface and states.
- Republic [authentication](https://github.com/AstraFoundry/republic/blob/main/docs/guides/authentication.md) and [codex provider](https://github.com/AstraFoundry/republic/blob/main/docs/providers/codex.md).
