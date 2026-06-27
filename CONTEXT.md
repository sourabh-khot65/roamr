# roamr — domain model

The ubiquitous language for roamr. Architecture vocabulary (module, seam, depth,
adapter…) lives in the design discussion; this file names the **domain** concepts
the code should be named after. Decisions that close a question off are recorded
as ADRs in `docs/adr/`.

## Core concepts

- **Network** — a single WiFi network as observed by a provider (SSID, band,
  RSSI, channel, PHY…). See `pkg/model`.
- **Score** — a Network's 0–100 quality estimate plus human-readable **reasons**
  (the "why"). A pure function of a Network and the provider's **Capabilities**.
- **Recommendation** — the engine's single-shot answer for *right now*: the
  saved+visible networks, ranked best-first, with the **instantaneous** switch
  decision (`ShouldSwitch`). Produced by `engine.Recommend`. SSID-unique — at
  most one entry per SSID (the best-scoring AP for that SSID this scan).

## Temporal recommendation (the `watch` path)

Concepts introduced to pull `watch`'s stateful logic out of the CLI and into the
engine as a deep, testable module.

- **Sampler** — a stateful object that owns one provider and produces a smoothed
  view of the networks over successive ticks. Clock-free: it does one tick of
  work per `Next` call and never sleeps; the frontend drives the cadence.
- **Sample** — one tick of the Sampler's output. The temporal counterpart to a
  Recommendation: networks ranked by **smoothed** score, plus the **durable**
  switch verdict. A distinct type from Recommendation so an instantaneous score
  and a smoothed score are never confused.
- **Smoothed score** — a network's score averaged over time with an EMA, so the
  recommendation does not flap on per-scan signal noise or 2.4/5 GHz
  band-steering jitter.
- **Streak** — how many consecutive ticks a challenger has led the current
  network by the switch margin.
- **Durable switch** — a switch advised only once the streak reaches the
  threshold (`NeedTicks`). The temporal hysteresis layered on top of the
  instantaneous score-margin hysteresis.
- **Eviction** — a network absent from the current scan loses its smoothing
  state; if it returns, it re-seeds fresh. Keeps Sampler state bounded and keeps
  out-of-range networks out of the switch decision. Smoothing is keyed by SSID
  (you connect to an SSID, not a BSSID).

## Notes for future explorers

- The **alert / settled** transition (announcing a durable switch once, then
  clearing it) is **presentation**, not Sampler state — each frontend owns its
  own notification policy. The Sampler reports the durable *truth*; the CLI
  edge-detects the change.
- Tuning knobs (EMA alpha, durable-tick threshold, switch margin) are injected
  into the Sampler via options with sensible defaults, so tests can pin them.
