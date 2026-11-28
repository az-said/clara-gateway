const path = location.pathname.match(/\/s\/([0-9a-f-]+)/i);
const sid = path?.[1] ?? new URLSearchParams(location.search).get("sid") ?? "";
const token = new URLSearchParams(location.search).get("t") ?? "";
const view = document.getElementById("view") as HTMLIFrameElement;
const cap = document.getElementById("cap") as HTMLElement;
const qs = `?t=${encodeURIComponent(token)}`;
let seq = 1;

function send(body: Record<string, unknown>): void {
  body.seq = seq++;
  void fetch(`/s/${sid}/input${qs}`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
}

cap.addEventListener("pointerdown", (e) => {
  const r = cap.getBoundingClientRect();
  send({ type: "click", x: Math.round(e.clientX - r.left), y: Math.round(e.clientY - r.top) });
  cap.focus();
});
cap.addEventListener(
  "wheel",
  (e) => {
    e.preventDefault();
    send({ type: "scroll", deltaY: e.deltaY });
  },
  { passive: false },
);
window.addEventListener("keydown", (e) => {
  if (document.activeElement !== cap) return;
  if (e.key.length === 1 && !e.ctrlKey && !e.metaKey) {
    send({ type: "text", text: e.key });
  } else {
    send({ type: "key", key: e.key });
  }
});

if (sid && token) {
  const es = new EventSource(`/s/${sid}/stream${qs}`);
  es.onmessage = (ev) => {
    try {
      const f = JSON.parse(ev.data) as { html?: string; event?: { html?: string } };
      const html = f.html || f.event?.html || "";
      if (html) view.srcdoc = html;
    } catch {
      /* ignore malformed frames */
    }
  };
}
