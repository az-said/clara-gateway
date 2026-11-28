import { createClient } from "@connectrpc/connect";
import { createConnectTransport } from "@connectrpc/connect-web";
import { RouterService, TaskState } from "../gen/clara/router/v1/router_pb";

const demoHeaders = { "X-Clara-Demo": "clara-demo" };

/** Connect-ES client for RouterService (ADR 0014). Gateway serves Connect at /. */
export function routerClient() {
  return createClient(
    RouterService,
    createConnectTransport({
      baseUrl: "",
      fetch: (input, init) => {
        const headers = new Headers(init?.headers);
        headers.set("X-Clara-Demo", demoHeaders["X-Clara-Demo"]);
        return fetch(input, { ...init, headers, credentials: "include" });
      },
    }),
  );
}

export async function listEnabledSlugs(): Promise<string[]> {
  const client = routerClient();
  const r = await client.listProviders({});
  return (r.providers ?? []).filter((p) => p.enabled).map((p) => p.slug);
}

const terminal = new Set<TaskState>([
  TaskState.COMPLETED,
  TaskState.FAILED,
  TaskState.CANCELLED,
  TaskState.TORN_DOWN,
]);

/** Gateway REST uses TASK_STATE_ stripped names ("COMPLETED"); Connect uses the enum. */
export function isTerminalState(state?: string): boolean {
  if (!state) {
    return false;
  }
  const key = state.replace(/^TASK_STATE_/, "") as keyof typeof TaskState;
  const v = TaskState[key];
  return typeof v === "number" && terminal.has(v);
}
