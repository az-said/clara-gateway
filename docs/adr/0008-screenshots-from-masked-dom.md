# ADR 0008: Screenshots are rendered from the masked DOM, never OCR-redacted from a real screenshot

- Status: Accepted (fixed by spec §6.3)
- Date: 2026-10-12

## Context

Pixel-based agents read screenshots. OCR-based redaction of a real screenshot is probabilistic: a missed glyph is a leak, and anti-aliasing, fonts and overlapping layers defeat OCR regularly.

## Decision

`clara-browser` streams the masked rrweb-style DOM into a second headless Chromium (the projection renderer) that has never seen a real value, and screenshots *that*. Pixels are masked by construction. The render must stay pixel-aligned with the real page so coordinate clicks map 1:1 (inline styles, proxied fonts, identical viewport).

OCR on the output is a defence-in-depth check (canary OCR in tests, `ScreenshotResponse.ocr_checked`), not the mechanism.

Canvas, WebGL and images with embedded text from authenticated origins cannot be text-masked: policy default blurs them, emits a `DegradedMasking` event, and the audit view shows it. The `skyfare` seat map is a canvas for exactly this reason.

## Consequences

- Two Chromium instances per session (real + renderer); budgeted at ~0.5–1 GB RAM per session in §4.2.
- The web projection (`secure.clara.example/s/<sid>`) and the MCP `screenshot` tool consume the same masked stream.
