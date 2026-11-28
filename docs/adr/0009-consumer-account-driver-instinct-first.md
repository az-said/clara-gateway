# ADR 0009: Closed agents are driven through the employee's own consumer account; Instinct is first; the instruction block is always visible

- Status: Accepted with recorded risk (spec §8.2, §13); transport choice is `OPEN` Q2
- Date: 2026-10-12

## Context

Instinct, Meta Muse and ChatGPT Agent have no partner API we can call today. Instinct in particular has no app: it is a phone number/email you text, bound to the user's phone number. To put Clara between an employee and such an agent, Clara has to speak to the agent the way the employee would. The founder has an Instinct account, so it is the first target.

## Decision

- `services/router/drivers/instinct/` is a **messaging driver**: it sends the composed, masked prompt (with attachments) over the iMessage bridge from the employee's enrolled identity and parses replies into `AgentEvent`s (`progress`, `question`, `final`). Questions are relayed to the employee detokenized; answers go back tokenized. Voice calls are out of scope; the driver asks Instinct to text.
- The `<duo_instructions>` block is plain, visible text in the conversation. It is never hidden, never steganographic, never an attempt to covertly steer the agent (founding brief §5.2). It is a usability measure; security comes from the agent holding only surrogates.
- For production, prefer enrolling a Clara-controlled persona number as the Instinct account identity so Instinct only ever knows the persona (Q2 option c). For the PoC, BlueBubbles on a Mac signed into the founder's Apple ID (Q2 option a).
- Other closed agents get drivers later behind the same `AgentProvider` interface; official APIs replace consumer-account drivers as they appear.

## Risks (for the humans; recorded here so nobody is surprised)

1. **Terms of service.** Driving a third-party consumer agent from a user's account through a bridge may conflict with the agent vendor's ToS. Mitigation: the instruction block is honest and visible; move to official APIs as soon as they exist; legal review before any paying customer uses a consumer-account driver.
2. **Prior memory.** If the employee used Instinct before Clara, Instinct already knows their real identity; Clara cannot scrub that. Documented to users; the production persona-number approach avoids it for new enrolments.
3. **Fragility.** Reply parsing depends on how Instinct phrases progress/questions/completions. The Phase 1 feasibility spike (`docs/spikes/instinct-feasibility.md`) exists to pin this down before the driver is written.
4. **Attachments and URLs.** Whether Instinct opens arbitrary URLs in its browser and accepts PDF attachments decides whether the web projection is viable for it. Also measured by the spike.

## Consequences

- The Instinct driver shipped in Phase 6 with a heuristic parser (ADR 0030). Q1 spike results still replace those patterns when they exist.
- `clara.router.v1.ProviderCapabilities.transport = "imessage"` for this driver; the gateway's `IMessageBridge` interface (ADR 0010) is shared between the employee channel and the Instinct transport.
