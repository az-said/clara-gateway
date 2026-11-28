"use client";

import { FormEvent, useCallback, useEffect, useState } from "react";
import { isTerminalState, listEnabledSlugs } from "../lib/router";

type Task = { task_id?: string; state?: string; masked_summary?: string; projection_url?: string };
type Panes = { agent_view?: string; merchant_view?: string; masked_prompt?: string };
type Audit = { chain_ok?: boolean; entries?: { sequence: number; kind: string; entry_hash: string }[] };
type Inbox = { messages?: { subject?: string; body?: string }[] };
type Approvals = { approvals?: { approval_id: string; summary: string; details?: Record<string, string> }[] };

const headers = { "Content-Type": "application/json", "X-Clara-Demo": "clara-demo" };

export default function Page() {
  const [text, setText] = useState("/openmuse book SF101 NYC to London");
  const [task, setTask] = useState<Task>({});
  const [panes, setPanes] = useState<Panes>({});
  const [audit, setAudit] = useState<Audit>({});
  const [inbox, setInbox] = useState<Inbox>({});
  const [approvals, setApprovals] = useState<Approvals>({});
  const [providers, setProviders] = useState<string[]>([]);

  useEffect(() => {
    fetch("/v1/session", { method: "POST", credentials: "include" })
      .then(() => listEnabledSlugs())
      .then(setProviders)
      .catch(() => undefined);
  }, []);

  const refresh = useCallback(async (id: string) => {
    const t = (await (await fetch(`/v1/tasks/${id}`, { headers, credentials: "include" })).json()) as Task;
    setTask(t);
    setPanes((await (await fetch(`/v1/tasks/${id}/panes`, { headers, credentials: "include" })).json()) as Panes);
    setAudit((await (await fetch(`/v1/tasks/${id}/audit`, { headers, credentials: "include" })).json()) as Audit);
    setInbox((await (await fetch(`/v1/inbox`, { headers, credentials: "include" })).json()) as Inbox);
    setApprovals((await (await fetch(`/v1/approvals`, { headers, credentials: "include" })).json()) as Approvals);
    return t.state;
  }, []);

  useEffect(() => {
    if (!task.task_id) return;
    let stop = false;
    const tick = async () => {
      const st = await refresh(task.task_id!);
      if (!stop && !isTerminalState(st)) setTimeout(tick, 600);
    };
    tick();
    return () => {
      stop = true;
    };
  }, [task.task_id, refresh]);

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    const r = await fetch("/v1/chat", {
      method: "POST",
      headers,
      credentials: "include",
      body: JSON.stringify({ text }),
    });
    const t = (await r.json()) as Task;
    setTask(t);
  }

  return (
    <>
      <header>
        <b>DUO</b>
        <span>{task.state ?? "demo-auth"}{providers.length ? ` · ${providers.join(" / ")}` : ""}</span>
      </header>
      <main>
        <section className="pane">
          <h2>Agent sees (persona)</h2>
          <pre>{panes.agent_view || panes.masked_prompt || "—"}</pre>
        </section>
        <section className="pane">
          <h2>Merchant receives (real)</h2>
          <pre>{panes.merchant_view || "—"}</pre>
        </section>
        <section className="chat">
          <h2>Web chat</h2>
          <form onSubmit={onSubmit}>
            <input value={text} onChange={(e) => setText(e.target.value)} aria-label="chat" />
            <button type="submit">Send</button>
          </form>
          <div>
            {task.task_id ? `task ${task.task_id}` : ""}
            {task.projection_url ? (
              <>
                {" · "}
                <a href={task.projection_url} target="_blank" rel="noreferrer">
                  projection
                </a>
              </>
            ) : null}
          </div>
          {task.task_id ? (
            <>
              <button
                type="button"
                onClick={() =>
                  fetch(`/v1/tasks/${task.task_id}/takeover`, {
                    method: "POST",
                    headers,
                    credentials: "include",
                    body: JSON.stringify({ start: true }),
                  })
                }
              >
                Take over
              </button>
              <button
                type="button"
                onClick={() =>
                  fetch(`/v1/tasks/${task.task_id}/cancel`, {
                    method: "POST",
                    headers,
                    credentials: "include",
                    body: JSON.stringify({ reason: "console" }),
                  }).then(() => task.task_id && refresh(task.task_id))
                }
              >
                Cancel
              </button>
            </>
          ) : null}
        </section>
        <section className="audit">
          <h2>
            Audit chain <span className={audit.chain_ok ? "ok" : "bad"}>{audit.chain_ok ? "✓" : ""}</span>
            {" · "}inbox {(inbox.messages ?? []).length}
          </h2>
          <pre>
            {(audit.entries ?? [])
              .map((e) => `${e.sequence} ${e.kind} ${e.entry_hash?.slice(0, 12)}`)
              .join("\n") || "—"}
          </pre>
          <h2>Approvals</h2>
          {(approvals.approvals ?? []).map((a) => (
            <div key={a.approval_id}>
              <pre>{a.summary}</pre>
              <button
                type="button"
                onClick={() =>
                  fetch(`/v1/approvals/${a.approval_id}/resolve`, {
                    method: "POST",
                    headers,
                    credentials: "include",
                    body: JSON.stringify({ outcome: "approved" }),
                  }).then(() => task.task_id && refresh(task.task_id))
                }
              >
                Approve
              </button>
            </div>
          ))}
        </section>
      </main>
    </>
  );
}
