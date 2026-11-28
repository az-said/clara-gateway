# apps/projection

Vite + TypeScript viewer an agent's own browser loads at `secure.clara.example/s/<sid>?t=<token>` (placeholder host, Q4). It replays the masked DOM stream from `clara-browser` and forwards pointer/keyboard events over the same origin.

Clara and CI do not need Node: `clara-browser` embeds the same protocol as `GET /s/<sid>` (ADR 0029). Use this package when iterating on fidelity.

```sh
make clara   # clara-browser already serves /s/<sid>
cd apps/projection && npm install && CLARA_BROWSER_URL=http://127.0.0.1:8790 npm run dev
# open http://127.0.0.1:4173/s/<sid>?t=<token>
```
