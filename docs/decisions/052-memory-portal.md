# ADR 052: Memory portal that captures locally and forwards to memory gateways

## Status

Proposed

## Context

Users want what they say, read and discuss with coding agents to reach the memory their agents recall from. Memory gateways such as PowerContext and Nowledge Mem already extract, consolidate, version and recall memory, and model gateways such as magpie already inject recall into agent requests. They do not see dictation, on-screen text, selections or agent sessions that do not pass through them. Arion already reads some of that data and already has a local inference route and an encrypted vocabulary that biases recognition.

Current rules forbid most of it: [PRV-02](../../specs/005-privacy.md) allows no screenshot or OCR, [MEM-01](../../specs/003-memory-sync.md) keeps app and selection context session-only, and [MEM-07](../../specs/003-memory-sync.md) admits only approved terms into recognition.

## Decision

- Arion is a collector: it captures, redacts, stores encrypted and forwards evidence. It does not keep a second long-term memory. The gateway owns extraction and recall.
- Every source is off by default and has its own switch. Screen text is captured only on explicit request, for the frontmost window, with system OCR; the image is never kept. Agent sessions are read from local session files, read-only.
- All portal inference goes through the existing Arion LLM gateway, local by default. Cloud processing of portal sources needs its own per-source confirmation and never follows the polishing choice. Embeddings are the gateway's job.
- PowerContext is the first gateway adapter and Nowledge Mem the second, behind one core port.
- Memory feeds recognition in two ways: suggestions that become ordinary approved hotwords only when the user adds them, and scene hotwords that fill only the unused hotword budget, off by default until a private evaluation shows no regression.
- Evidence is stored in SQLCipher Community 4.21 (BSD-3-Clause), built through CGo with FTS5: authenticated page encryption (AES-256 with per-page HMAC) with its key in the OS keystore, so a record, its search postings and its outbox entries commit in one transaction. Temporary storage stays in memory. Chinese search uses the FTS5 trigram tokenizer, with a scan for one- and two-character queries.
- The LLM gateway can serve local gateways over a loopback, key-protected endpoint, off by default. A read-only MCP server reaches the app over a private local socket.

[012 Memory portal](../../specs/012-memory-portal.md) states the requirements. PRV-02, MEM-01, MEM-07 and SPH-11 point to it for the portal's exceptions.

## Consequences

- Arion becomes a resident collector for users who turn the portal on. Trust rests on defaults off, per-source and per-target permission, a visible remote notice and redaction before storage.
- Arion depends on gateway APIs it does not control. Adapters check health and capabilities before delivery, and contract tests use local fakes; real gateway runs belong to the private evaluation repository.
- SQLCipher adds a native SQLite and crypto-provider build to the macOS and Windows packages, with its license notices.
- Evidence once delivered cannot be recalled by Arion; deletion at the gateway is requested, not guaranteed.
- Recognition gains a new term source. Suggestions keep the approval boundary; scene hotwords are the only path where unapproved text can bias recognition, so they ship behind evaluation.
- Meeting recording is a separate feature and is not part of this decision.

## Alternatives considered

- **A full memory store inside Arion.** Rejected: it would compete with the gateways as the source of truth and duplicate extraction, versioning and recall.
- **A connector only, without local processing.** Rejected: raw text would leave the device unredacted and nothing would survive a gateway outage.
- **Continuous screen recording, as Rewind does.** Rejected: it needs a new privacy model, storage and energy budget, and the explicit capture covers the stated need.
- **An Arion model proxy for agent traffic.** Rejected: magpie and PowerContext's own gateway already do recall injection.
- **SQLite with ncruces/go-sqlite3 Adiantum or XTS encryption.** Rejected: no CGo, but its page encryption is not authenticated, which PRV-04 requires.
- **The existing encrypted-file snapshot with an in-memory index.** Rejected: every append, retry update or retention delete rewrites the whole file, and the index is rebuilt at each start.
- **Local embeddings in Arion.** Rejected: gateways embed with their own models and accept text, so Arion's vectors would be unused.
- **Auto-approving frequent terms.** Rejected: misrecognized or OCR-garbled terms would bias every recording and would violate MEM-02.

## References

- [012 Memory portal](../../specs/012-memory-portal.md)
- [Cloud polishing](../project/cloud-polishing.md) for the LLM gateway routing
- [Closed-loop memory research](../research/closed-loop-memory.md)
- PowerContext: <https://github.com/oceanbase/powercontext>
- Nowledge Mem API: <https://mem.nowledge.co/docs/api>
- magpie gateway request hooks: <https://github.com/yetone/magpie>
