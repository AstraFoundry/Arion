# 012 Memory portal

Arion captures evidence on this device, redacts it, keeps it encrypted, and forwards it to memory gateways the user connects. It does not build long-term memory of its own; extraction, consolidation and cross-agent recall belong to the gateway. Memory then feeds Arion's own recognition vocabulary. [ADR 051](../docs/decisions/051-memory-portal.md) records the decision.

## Requirements

### Switches and sources

MPT-01: `Preferences.Memory` is a new field on the preferences record. A missing field, including in profiles written before it existed, means the portal is off, every source is off, no target is connected and scene hotwords are off. `Enabled` is the master switch. Turning it off stops every capture and every delivery at once and keeps stored evidence until the user deletes it (MPT-06). Turning a source off stops that source only.

MPT-02: The sources are, each with its own switch:

| ID | What one record holds | When |
| --- | --- | --- |
| `dictation` | The final text Arion committed into a field, with the target app | After a successful commit; previews, drafts, cancelled and rejected work never |
| `selection` | The selected text of the current selection offer | Only when the user chooses **Save to memory** on the selection bar (MPT-15) |
| `clipboard` | A text entry clipboard history recorded | Only while clipboard history is on; it follows the history's exclusions ([010](010-clipboard.md)); files and images never |
| `agents` | One user prompt or one assistant reply from a local agent session file | While the client's switch is on (MPT-04) |
| `screen` | The text recognized in the frontmost window | Only on the capture shortcut (MPT-05) |

Secure fields, secure input, Arion's own windows and apps in `Memory.ExcludedApps` produce no record from any source. A source that has nothing to read produces nothing, never an empty record.

MPT-03: An evidence record has a source kind, a stable `SourceID`, the app identifier and display name when known, the http(s) host when known, a capture time, the agent client and session for `agents`, the text, and the redaction counts by kind (MPT-07). `SourceID` is deterministic, so capturing the same thing twice yields the same ID: `agents` uses client, session ID and turn identity; other kinds use the kind plus a SHA-256 of the normalized text and app identity within the same UTC day. Text over 32 KiB is split on paragraph, then sentence, then rune boundaries into ordered chunks of at most 32 KiB, each its own record with a chunk index.

MPT-04: Agent sessions are read from the files the clients write on this machine: Claude Code and Codex. Each client has its own switch and is shown only when its session directory exists. Reading is read-only and starts at the moment the client is switched on; earlier sessions are not imported. Only user prompts and assistant reply text become records; tool calls, tool results, reasoning, attachments and system records are skipped. Each parser declares the file versions it understands. A file of an unknown version or a line that fails to parse puts that client into a visible `parse_failed` state with a stable code and stops reading that file; it is never skipped silently. Paths, session titles and content are never logged.

MPT-05: Screen text is captured only on explicit request: the `Memory.CaptureShortcut` (off by default). Settings offers no capture button, because while Settings is in front there is no other window to capture and Arion never retargets the previous app. One request captures one image of the frontmost window, not the full screen, recognizes its text with the system OCR (Vision on macOS, `Windows.Media.Ocr` on Windows) in Simplified Chinese and English, and discards the image in memory; the image is never written to disk, logged or sent. macOS asks for Screen Recording access the first time; denial shows a stable code and a button to the system setting. Secure input, Arion's windows and excluded apps capture nothing, and a capture whose frontmost window changed before recognition finished is dropped without recognition or storage. On Windows, `Windows.Media.Ocr` needs package identity, which the current installer does not give; screen text there reports `UNSUPPORTED` until it does. The capture capsule shows capturing, saved (with the number of characters) or the failure.

### Processing and storage

MPT-06: Evidence is stored in one local SQLCipher database (page encryption with per-page HMAC, [ADR 051](../docs/decisions/051-memory-portal.md)) under [PRV-04](005-privacy.md), with its key in the OS keystore and temporary storage in memory; a key or tag failure fails closed and is shown. The store keeps per-target delivery state (the outbox), supports full-text search including Chinese, and deletes records older than `Memory.RetentionDays` (default 30, 1 to 365). **Delete all** removes every record and the outbox. Capture never waits for the network, a gateway or inference.

MPT-07: Before a record is stored, deterministic redaction replaces secrets with a `[redacted:<kind>]` marker: private key blocks, bearer and basic authorization values, well-known API key and token prefixes, passwords in URLs, JWTs and card numbers that pass the Luhn check. The record keeps how many of each kind were replaced, never the values. Redaction runs on every source, before storage and before any inference.

MPT-08: Inference for the portal goes through the Arion LLM gateway, the component that already routes polishing to the local worker or the connected cloud model. The portal adds tasks to it through a core port; it never starts its own model process or calls the worker directly. `Memory.Engine` is `local` by default. Choosing `cloud` needs a connected cloud model and sends a source's text only for sources listed in `Memory.CloudSources`, which the user confirms one by one; the polishing engine choice never implies it. Dictation and polishing run first; portal tasks wait and are cancelled when a dictation starts. A failed or timed-out task leaves the record stored as captured and retries later. In this version the only portal task is term normalization (MPT-12); chunking and redaction are deterministic.

### Gateways

MPT-09: A target is a memory gateway: `powercontext` or `nowledge`. Connecting takes a base URL and an optional API key and succeeds only when the gateway's health check does. The key is stored in the OS keystore, one item per target, and is never shown again or logged. A loopback address (`127.0.0.1`, `::1`, `localhost`) is accepted as is. Any other host requires the user to confirm that evidence leaves this device; the target then shows that it is remote for as long as it is connected. Each target has its own list of allowed sources, empty when connected; nothing is delivered until the user allows a source.

MPT-10: Delivery sends each stored record whose source the target allows, once, in batches (at most 128 records for PowerContext). The gateway's idempotent source ID is `SourceID`, so a resend never duplicates. Failures retry with exponential backoff up to one hour; a rejected credential, an unreachable host and a rejected payload are distinct stable codes on the target, never silent. Disconnecting deletes the key and that target's outbox; records already delivered stay at the gateway. **Delete all** offers to ask each connected target to delete what it received and reports per target whether that succeeded; Arion cannot promise deletion at the gateway.

MPT-11: Recall asks a target for prepared context with a scope and a query: PowerContext `context/prepare`, Nowledge memory search. The scope is the current app identifier, plus the host or repository when known. Recall serves MPT-12 and MPT-13 and the read-only MCP server (MPT-16). A recall that fails or exceeds its deadline yields nothing and is never retried in the foreground.

### Feedback into recognition vocabulary

MPT-12: Memory suggests terms for the vocabulary. Candidates come from stored evidence and from recall: personal names, Latin identifiers and codes as [`domain.ContextTerms`](../packages/core/domain/terms.go) extracts them, CamelCase and snake_case identifiers, and repository and file names. A candidate must pass the hotword rules of [MEM-07](003-memory-sync.md) (length, characters, model delimiters), must not already be an approved term or a dismissed suggestion, and must appear in at least 3 distinct records on at least 2 different UTC days. When `Memory.Engine` allows it, the gateway may normalize the spelling and merge variants of one term; its output passes the same rules, and an invalid output keeps the deterministic candidate. Settings shows at most 20 suggestions, most frequent first, each with its source kinds and count. **Add** saves it through `AddHotword` with memory provenance, so it becomes an ordinary explicit hotword: recognition, rewrite recall and sync follow MEM-07 and MEM-01, and a keyboard reading follows MEM-08 only after the user confirms one. **Dismiss** adds it to an encrypted suppression list and it is never suggested again. Suggestions are not synced and influence nothing until added.

MPT-13: Scene hotwords, off by default (`Memory.SceneHotwords`), add memory terms to a recording's hotword snapshot without approval. On a focus change Arion computes, in the background, the scene's term set from local evidence and recall for the same scope and caches it in memory for 10 minutes. At recording start the snapshot ([SPH-11](002-speech-pipeline.md)) first selects approved terms as MEM-07 orders them, then adds scene terms into the remaining budget, at most 16 terms and 512 code points of it; scene terms never displace an approved term. Recording never waits for the set: a missing cache adds nothing. Scene terms are not persisted, not synced, not sent to the keyboard and not rewrite recall terms. A scene term that is used and left unedited counts toward MPT-12's threshold; a scene term the user corrects away is excluded from that scene's set for 7 days. Release requires the private evaluation in MPT-A12.

### Serving models and recall

MPT-14: The Arion LLM gateway can serve gateways on this machine, off by default (`Memory.Endpoint`). It listens only on `127.0.0.1` on a free port, requires a random 256-bit bearer key kept in the OS keystore and shown masked with copy and regenerate, and exposes OpenAI-compatible `GET /v1/models` and `POST /v1/chat/completions` routed to the local worker only: one shared key proves possession, not who the caller is, so the endpoint never uses the cloud model. Requests wait behind dictation and polishing like portal tasks (MPT-08) and are logged with the fixed caller code `endpoint`, never content. Per-caller keys, and cloud use for a caller the user allowed, are not part of this version. `POST /v1/embeddings` answers `501` until an embedding model is provisioned under [006](006-models.md). The worker itself keeps its private socket and opens no TCP listener.

MPT-15: While the portal and the `selection` source are on, the selection bar shows **Save to memory** after Add to vocabulary. It stores the current offer's text as a `selection` record and dismisses the bar; a secure field refuses, as SEL-04 does.

MPT-16: Arion provides a read-only MCP server for local agent clients, off by default. It runs over stdio as `arion mcp`, which an agent client launches, and talks to the running app over a per-user private local socket (Unix domain socket on macOS, named pipe with a per-user ACL on Windows); it opens no TCP port. It offers two tools: search stored evidence (full-text, newest first, at most 20 results of at most 2 KiB each) and recall from a connected target. It never writes, deletes or exposes raw files. Each call is refused while the portal is off.

### Settings and diagnostics

MPT-17: Settings has a **Memory** section after Vocabulary: the master switch; Sources (one row per source, the agent clients nested under `agents`, the capture shortcut and the last capture's state under `screen`, each with its status); a Memory gateways row showing the connected gateways' icons, which opens a list of PowerContext and Nowledge Mem, each opening its own page with connect, health, the remote notice, allowed sources and pending count; Processing (`Memory.Engine` and the per-source cloud confirmations, scene hotwords, the model endpoint); Data (record count, retention, Delete all). Settings › Vocabulary shows the suggestions card (MPT-12) above the term list while there are suggestions. All copy comes from the English and Simplified Chinese catalogs.

MPT-18: Logs follow PRV-05: record counts, durations, queue depth, target and source IDs and stable codes only; never evidence text, OCR text, prompts, app window titles, paths, URLs with credentials or keys.

## Acceptance

| ID | Scenario |
| --- | --- |
| MPT-A01 | An old profile without `memory` loads with the portal off; turning the master switch off stops capture and delivery while stored records remain; each source switch is independent |
| MPT-A02 | Each source produces a record only in the situation MPT-02 names; previews, cancelled dictations, secure fields, excluded apps and Arion's windows produce none |
| MPT-A03 | The same capture twice yields one `SourceID`; text over 32 KiB is split into ordered chunks at boundaries; redaction replaces each listed secret kind and keeps only counts |
| MPT-A04 | Agent parsers turn fixture sessions of both clients into prompt and reply records only, start at enable time, and report `parse_failed` on an unknown version without reading further |
| MPT-A05 | The store encrypts at rest, fails closed on a wrong key and a corrupted page, searches Chinese and English, applies retention and Delete all, and capture proceeds while every target is down |
| MPT-A06 | Portal inference goes through the gateway port; `cloud` sends only confirmed sources; a dictation start cancels a running portal task |
| MPT-A07 | Connecting succeeds only on a passing health check; a non-loopback host needs the remote confirmation; nothing is delivered before a source is allowed; credentials are in the keystore only |
| MPT-A08 | Delivery against a local fake of each gateway batches, resends idempotently, backs off, and reports each failure code; disconnect deletes the key and outbox |
| MPT-A09 | Suggestions appear only after 3 records on 2 days, never for approved or dismissed terms; Add creates an explicit hotword that enters the next recording's snapshot; Dismiss suppresses across restart |
| MPT-A10 | Scene terms fill only the remaining snapshot budget within 16 terms and 512 code points, never displace approved terms, never delay recording start and never persist |
| MPT-A11 | The model endpoint listens on loopback only, rejects a missing or wrong key, answers chat completions through the local worker only and `501` for embeddings |
| MPT-A12 | Private evaluation in `Arion-evaluation` compares recordings with and without scene terms on recurring-term hits, unrelated-scene insertions, silence and hotword echo (SPH-13); scene hotwords stay off by default until it shows no regression on the controls |
| MPT-A13 | `go test ./ui/app` renders the Memory section and the suggestions card in both locales, including connect, remote notice, failure codes, capture states and Save to memory on the selection bar |
| MPT-A14 | The MCP server answers both tools over stdio against a running app, refuses while the portal is off, opens no TCP port and never writes |
| MPT-A15 | On macOS, with Screen Recording access, the capture shortcut on the owned editor stores its visible text and writes no image file; without access it reports the denial code |
