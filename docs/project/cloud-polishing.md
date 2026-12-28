# Cloud polishing

Optional polishing with a cloud model the user connects ([ADR 022](../decisions/022-cloud-polishing.md), [CLD-01–05](../../specs/009-contextual-rewrite.md#cloud-polishing)). The UI calls `runtime.Actions` and reads `runtime.State.Cloud`; it never imports `infrastructure/cloudpolish`. The composition root (`bootstrap`) owns the service and routes each rewrite request to the local worker or the cloud through `polishRouter`, by `Preferences.PolishEngine`.

## Where the user sets it up

One decision per page:

- **Onboarding** shows the same polish choice after the recognition download. Choosing Cloud and continuing opens the compact cloud pages before permissions unless the active connection already has a model and no outstanding failure. A configured user can still open setup. Skip leaves the step without a model. Formatting and context stay in Settings.
- **Settings › Speech & Polish** ([ADR 027](../decisions/027-speech-polish-settings.md)) follows the text's path. **Recognition** holds the recognition model row. **Polish** holds the polish switch (**Polish** / **润色**) and **Runs on** (This device / Cloud), then, while Cloud is chosen, one **Cloud model** row (the provider's mark and the model). **Formatting** holds **Punctuation** (English lists Smart, Complete and Omit last mark; Simplified Chinese also lists 空格代替标点; a saved spaces value stays until the user picks another mode) and Match the app. **Context** comes last. Formatting and Context show only while polishing runs. Every explanation is a tooltip on the row's info hint. The title's back button steps out one page at a time.
- **The cloud pages** have two levels. The list shows the provider **In use** first (its account or "API key", Disconnect, and the **Model** combobox), then **Accounts & subscriptions** (ChatGPT and DeepSeek Platform) and **API keys** (OpenAI, Anthropic, Google Gemini, DeepSeek, OpenRouter, TrustedRouter, OpenAI compatible, Anthropic compatible). A row opens the provider's page: Sign in with ChatGPT or DeepSeek, the masked API key with Connect, a base URL plus API key for a compatible endpoint, or, for a saved provider, **Use**. The provider in use carries a check. A saved one carries **Use**, which switches to it from the list too. Opening a page never switches. Connecting a new provider makes it the provider in use and returns to the list.
- **Compatible endpoints.** `openai-compatible` and `anthropic-compatible` take a base URL and an API key. The address is required, must be `http` or `https` with a host, and is stored without a trailing slash. A query, fragment, or userinfo is rejected. The placeholder shows an address ending in `/v1`, which is the prefix most of these servers expect. Fixed providers ignore a base URL and keep their own endpoints. Arion maps the two ids onto Republic `openai` and `anthropic` and passes the stored address as `APIBase`. It does not read `REPUBLIC_*_API_BASE` or `ANTHROPIC_BASE_URL` for this path. OpenAI-compatible polish uses chat completions (`/chat/completions`). Anthropic-compatible polish uses the messages API. Connect still succeeds only when `ListModels` does: a proxy with no `/models` cannot be saved. A Responses-only OpenAI proxy is not this provider.
- **Default model.** A newly connected provider without a chosen model starts on its fast tier from its own model list (`cloudpolish.DefaultModel`): GPT Luna, else mini (ChatGPT, OpenAI, OpenAI compatible); Claude Haiku (Anthropic, Anthropic compatible); DeepSeek Flash, else `deepseek-chat`; Gemini Flash-Lite, else Flash; the same tiers under vendor prefixes on OpenRouter and TrustedRouter. The newest version wins, and an undated alias wins over its dated snapshot. Preview, experimental, realtime, audio, image, search, transcription, embedding and vision variants are skipped. The model is stored with the provider's credential and in `Preferences.CloudModel`. A chosen model is never replaced. Requests keep thinking off; the only reasoning setting is the opt-in below. A compatible list with no tier match leaves the choice to the user.
- **TrustedRouter.** Republic does not register it, so `cloudpolish.trustedRouterSpec` declares `https://api.trustedrouter.com/v1` with chat completions. Its model list is public: Arion checks the key with `GET /key`, then reads the text models from `GET /models?output_modalities=text` without the key. Its requests carry `X-Title: Arion`.
- Providers are shown by their [LobeHub](https://icons.lobehub.com) marks, TrustedRouter by its own.
- Enabling local polishing in Settings also offers Download before provisioning missing resources. Installed verified resources load automatically. Startup and switching back to local never resume an unconfirmed or cancelled download; queued work from an older choice is cancelled before it can download.
- The context switches (cursor, screen, history) are shared by both engines. Enabled sources reach the selected cloud provider for spelling selection and final editing ([ADR 043](../decisions/043-context-aware-polishing.md)); the tooltip discloses that transmission. Match the app chooses the scene locally.

## What views call

These return immediately; results arrive in `State.Cloud`.

| Method | Effect |
| --- | --- |
| `SignInDeepSeek()` | Opens the DeepSeek Platform authorization page in the browser with a random loopback port and PKCE. Platform usage may incur charges. |
| `SignInChatGPT()` | Opens `auth.openai.com` in the browser; one callback on `127.0.0.1:1455`. Phase `signing_in`, then `connected` or back to the previous connection. |
| `ConnectCloudKey(provider, key, baseURL)` | Lists the provider's models with the key (phase `verifying`); stores it for that provider only if that works, and makes that provider active. `baseURL` is required for `openai-compatible` and `anthropic-compatible` and ignored for a fixed provider. Other providers' keys stay. |
| `ActivateCloud(provider)` | Makes a provider that already has a stored credential active, without asking for the key again. Views call it only from a **Use** button. |
| `CancelCloud()` | Stops a sign-in or key check. |
| `DisconnectCloud()` | Deletes the active provider's credential and the active-provider pointer. Other providers' keys stay. |
| `ListCloudModels()` | Lists the connected provider's models; views call it once when the rows show without a list. |

The chosen model is a preference (`UpdatePreferences` with `CloudModel`), applied to the service with `SetModel`.

## What views read

`State.Cloud`: `Phase` (`disconnected`, `signing_in`, `verifying`, `connected`), `Provider`, `Email` (ChatGPT only), `Models`, `Listing`, `Saved` (provider ids that still have a credential), `Failure`, `FailureProvider`. Failure codes (`runtime.CloudCodes`) equal the `cloudpolish.Code` constants; a test parses those constants and checks both lists. `CANCELLED` shows nothing. `FailureProvider` names who the failure belongs to: the provider a key or sign-in tried, or the connected provider when its model list or a later request failed. That sentence stays on the page that submitted it until the user leaves the page or edits the key; the list and every other provider do not repeat it. A failed model list of the connection in use is shown with that connection and offers **Retry**. A keychain failure with no provider stays visible so a failed save is not silent.

Key verification and model refresh use body-free GET requests. Authentication failures and HTTP 401 report `REJECTED`; a bare HTTP 403, rate limit, server failure or invalid model-list response reports `MODELS`. Connection failures report `NETWORK`. A failed check never replaces a saved credential, and a failed refresh keeps the existing model list. Model-list diagnostics retain only the stable failure code and available HTTP status; see [logging](../backend/logging.md).

## Credential and startup

- One OS credential item per provider: service `Arion`, account `cloud-polish/<provider>` (`keystore.CloudPolishProviderAccount`). JSON with the provider and an API key, a DeepSeek account grant or the ChatGPT refresh token, account ID and email, plus the model last chosen for that provider. A compatible provider's JSON also has `baseUrl`.
- Account `cloud-polish` stores only which provider is active (`{"provider":"<id>"}`). It holds no key. A previous build stored the whole credential there. Load copies that secret to `cloud-polish/<provider>` when that provider has no item yet, then rewrites `cloud-polish` as the pointer.
- Choosing **Use** on a provider that already has an item makes it active and restores its model. The key is not copied into the UI. The provider list offers Use on those rows.
- At launch the service reads the items off the main thread, without network. The active provider opens on first use: a ChatGPT connection trades its refresh token for an access token then and stores a rotated refresh token on the ChatGPT item only.
- Disconnect deletes the active provider's item and the pointer. The other items remain, and Use on one of those providers makes it active again.
- Republic signs every request; ChatGPT requests go to the Codex backend with `originator: arion`. Requests use the system proxy through the default transport.

## DeepSeek Platform

The `deepseek-account` connection uses the [Harness protocol](../decisions/051-account-polishing-fallback.md). The separate `deepseek` API-key item keeps its existing model. On sign-in, Arion initializes authorization at `https://platform.deepseek.com/auth-api/v0/dsh/auth_init`, opens only the same origin's `/dsh/authorize` and exchanges the one-time code and PKCE verifier at `auth_exchange`. Device identity uses a random UUID stored as `cloud-polish/deepseek-device`. A cancelled attempt cannot install a grant. Disconnect deletes the local grant and attempts `/auth-api/v0/users/logout` even when revocation may fail offline.

Inference uses `x-dsh-auth-token` at `https://api.deepseek.com` for `GET /models` and `POST /anthropic/v1/messages`. Redirects are disabled. Expired grants require sign-in again. No automatic switch to the API key or another provider occurs.

## Requests

- Final-only scheduling with a 15 s deadline for all stages. `infrastructure/llm/rewrite` is shared with the local worker: speech cleanup, optional context-backed spelling selection, then scene formatting. The recipe is versioned `cloud+<SelectedVersion>`. Cursor, screen and history follow the same `ContextPolicy` switches as the local engine; recalled terms and prior recognized source also inform selection.
- A rewrite binds its provider/model once. The provider adapter converts chat messages and enforces completion/refusal checks. API models receive the stage output cap. The shared recipe leaves thinking off (`AllowThinking` zero value). The local worker writes that policy as `chat_template_kwargs.enable_thinking`. The cloud adapter sends Republic `reasoning_effort: "none"`, and Republic translates it: OpenAI and TrustedRouter chat use `reasoning_effort`; OpenAI responses, ChatGPT Codex, OpenRouter and DeepSeek responses use `reasoning.effort`; Anthropic and DeepSeek chat use `thinking: {"type": "disabled"}`; Gemini uses `thinkingBudget: 0`. A model whose reasoning is mandatory answers HTTP 400 "cannot be disabled" (OpenRouter does so before routing, so its dashboard logs nothing); by default the request fails and the raw text is used. The switch "Allow reasoning when required" (`Preferences.CloudReasoning`, off by default, applied with `SetReasoningFallback`) lets the adapter retry with `minimal`, then `low`, remember the accepted effort per provider and model, and fail if `low` is refused too. Turning it on can slow polishing for those models only; models that accept `none` are unaffected. Any other rejection fails the request without a retry. Gemini 2.5 Pro cannot disable thinking. Gemini 3 and 4 have no hard off switch; a lone zero budget may map to a thinking level. The ChatGPT Codex transport rejects token caps and uses the overall deadline. Native grammar/cache fields stay in the local adapter; cloud choices pass the same domain validator.
- Both stages receive enabled reference context. The formatter receives escaped JSON inside a user-message `<context>` block, followed by the edited `<source>`; current speech takes precedence. Earlier recognition and recalled candidate terms remain selector-only inputs. A rewrite makes up to two provider calls, with no live cloud previews.
- The connected provider page offers an optional local model download with size and cancellation. After a connection failure or timeout, a verified installed worker can run the original request once within the shared deadline ([CLD-04](../../specs/009-contextual-rewrite.md#cloud-polishing)). The same validator checks either proposal. Unrecovered failures deliver local cleanup and record `unavailable` or `timeout`.
- A fallback tells the user why. The adapter classifies a completion failure into a content-free category (`domain.Polish*`: reasoning required, rate limited, credits exhausted, credential rejected, model unavailable, model not found, timeout); `CorrectionReady.Detail` carries it. After the dictation completes, the capsule shows a polish note (title plus one next step, `copy.PolishNote*`) for a few seconds, once per provider, model and category per run. Wording follows the provider (key or sign-in) and the "Allow reasoning when required" switch. Other failures stay silent.
- API-key provider IDs are in `cloudpolish.KeyProviders` and `runtime.CloudKeyProviders`; display names are in `ui/shared/config`.

## Verification

`go test ./infrastructure/cloudpolish ./ui/app` runs against local fakes, including the ChatGPT flow on port 1455. `bootstrap` tests need macOS or Windows. The DeepSeek Platform initialization request returned a valid browser destination and cancellation returned HTTP 200 in a credential-free smoke check. Authenticated sign-in and inference against the real services remain open (CLD-A05).

[Shared-pipeline verification](https://github.com/AstraFoundry/Arion-evaluation) (`benchmarks/runs/unified-polishing-v1/README.md`) records complete desktop/core checks and actual local model/worker runs. One context fixture repeatedly times out, and its isolated recheck fails session erasure. Real cloud service and microphone-to-editor acceptance remain open. The staged runner snapshots the shared `llm/rewrite` package along with its adapters.

The [OpenAI gateway integration run](https://github.com/AstraFoundry/Arion-evaluation) (`benchmarks/runs/cloud-polishing-gateway-v1/README.md`) exercises both `/v1/responses` and `/v1/chat/completions` over loopback HTTP through the production Republic transport and shared pipeline. Its 60 cases cover all context-switch combinations through coordinator delivery, reference-data boundaries, final-only scheduling, single commit, rejected/truncated responses, transient HTTP retries, cancellation and deadline recovery. Run from the repository root:

```sh
go test -race ./apps/desktop/infrastructure/cloudpolish -run '^TestOpenAIGateway' -count=1 -timeout=120s
```

Only the remote gateway replies and the coordinator's audio/recognition/editor ports are synthetic. These tests establish protocol and orchestration behavior; they do not establish real cloud inference quality, service latency, OS context capture or microphone-to-editor acceptance.

[Main-branch integration verification](https://github.com/AstraFoundry/Arion-evaluation) (`benchmarks/runs/cloud-polishing-main-v1/README.md`) additionally checks the current source-tag prompt format and punctuation forwarding, retaining final-only timing for both engines.
