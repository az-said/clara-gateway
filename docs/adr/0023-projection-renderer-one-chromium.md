# ADR 0023: Masked screenshots come from a projection page that never loaded the real DOM

- Status: Accepted
- Date: 2026-10-13

## Context

ADR 0008 requires screenshots to be rendered from the masked DOM in a second Chromium that has never seen a real value. Two full browser processes per session is the production budget (~0.5–1 GB). CDP driver is `rod` (ADR 0003).

## Decision

- Production: one Chromium for the real page, one for the projection renderer, same viewport (default 1280×800), inline CSS preserved via `document.documentElement.outerHTML` after mapping-table substitution.
- Tests / single-binary MVP: one Chromium process, two pages. The projection page is only ever given `document.write(maskedHTML)` — it does not navigate to the merchant. The real page is never screenshotted for the agent.
- Canvas / authenticated `<img>` cannot be text-masked; the projection clone has an empty canvas. That emits `DegradedMasking` (the `skyfare` seat map).
- `ocr_checked` on `ScreenshotResponse` means the masked HTML and PNG bytes were canary-scanned (and DLP-scanned). Tesseract OCR on pixels is defence-in-depth for Phase 6, not the Phase 3 mechanism.

Coordinate clicks use boxes from the real page's layout, which stays pixel-aligned with the projection as long as surrogate strings do not reflow the layout. Format-preserving personas keep this close; a mismatch is a degraded event, not a second execution.

## Consequences

- Agent `GET /screenshot` cannot leak canaries even if OCR is absent: the projection document has already been substituted.
- Production will split processes at deploy time without an API change.
