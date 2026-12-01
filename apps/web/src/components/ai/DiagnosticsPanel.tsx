"use client";
import { useEffect, useRef, useState } from "react";
import { aiFetch } from "@/src/lib/ai";
import styles from "./ai.module.css";

type Plan = {
  id: string;
  digest: string;
  status: string;
  policy: string;
  target: { id: string; label: string; host: string; port: number; username: string };
  commands: string[];
  expiresAt: number;
  output?: string;
  errorCode?: string;
};
const active = (status?: string) => status === "running" || status === "cancelling";

// This is a reviewed diagnostics workflow, not an unrestricted shell/agent mode.
export function DiagnosticsPanel({
  serverId,
  revision,
  onClose,
}: {
  serverId: string;
  revision: string;
  onClose: () => void;
}) {
  const [available, setAvailable] = useState(false);
  const [checked, setChecked] = useState(false);
  const [objective, setObjective] = useState("");
  const [plan, setPlan] = useState<Plan | null>(null);
  const [consent, setConsent] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const request = useRef<AbortController | null>(null);
  const identity = `${serverId}:${revision}`;
  const [bound] = useState(identity);
  const changed = bound !== identity;
  const [recent, setRecent] = useState<Plan[]>([]);
  const jobId = plan?.id;
  const jobStatus = plan?.status;

  useEffect(() => {
    const abort = new AbortController();
    aiFetch("execution/capabilities", { signal: abort.signal })
      .then((r) => r.json())
      .then((cap) => {
        if (!abort.signal.aborted) {
          setAvailable(
            cap.available === true &&
              Array.isArray(cap.serverIds) &&
              cap.serverIds.includes(serverId),
          );
          setChecked(true);
          if (cap.available === true && cap.serverIds?.includes(serverId)) {
            void aiFetch(`execution/plans?serverId=${encodeURIComponent(serverId)}`, {
              signal: abort.signal,
            })
              .then((r) => r.json())
              .then((data) => {
                if (!abort.signal.aborted) setRecent(data.plans || []);
              })
              .catch(() => {
                /* explicit refresh remains available */
              });
          }
        }
      })
      .catch(() => {
        if (!abort.signal.aborted) {
          setChecked(true);
          setError(
            "Diagnostics unavailable. An administrator must enable scoped permissions and trusted host keys.",
          );
        }
      });
    return () => {
      abort.abort();
      request.current?.abort();
    };
  }, [serverId]);

  useEffect(() => {
    if (!jobId || !active(jobStatus)) return;
    const abort = new AbortController();
    let timer: ReturnType<typeof setTimeout>;
    const poll = async () => {
      try {
        const latest: Plan = await (
          await aiFetch(`execution/plans/${jobId}`, { signal: abort.signal })
        ).json();
        if (!abort.signal.aborted) {
          setPlan(latest);
          if (active(latest.status)) timer = setTimeout(poll, 1500);
        }
      } catch {
        if (!abort.signal.aborted) {
          setError(
            "Job status unavailable. Do not approve a replacement plan until you verify the previous job.",
          );
          timer = setTimeout(poll, 3000);
        }
      }
    };
    timer = setTimeout(poll, 500);
    return () => {
      clearTimeout(timer);
      abort.abort();
    };
  }, [jobId, jobStatus]);

  async function perform(action: "propose" | "approve" | "cancel" | "refresh") {
    if (busy || (changed && action !== "cancel" && action !== "refresh")) return;
    const abort = new AbortController();
    request.current = abort;
    setBusy(true);
    setError("");
    try {
      if (action === "propose") {
        const result = await aiFetch("execution/plans", {
          method: "POST",
          signal: abort.signal,
          body: JSON.stringify({ serverId, configRevision: revision, objective }),
        });
        setPlan(await result.json());
        setConsent(false);
      } else if (plan) {
        if (action !== "refresh")
          await aiFetch(`execution/plans/${plan.id}/${action}`, {
            method: "POST",
            signal: abort.signal,
            body: JSON.stringify(action === "approve" ? { digest: plan.digest } : {}),
          });
        setPlan(
          await (await aiFetch(`execution/plans/${plan.id}`, { signal: abort.signal })).json(),
        );
      }
    } catch (err) {
      if (!abort.signal.aborted)
        setError(err instanceof Error ? err.message : "Diagnostic request failed");
    } finally {
      setBusy(false);
      request.current = null;
    }
  }

  return (
    <section className={styles.settings} aria-label="Approved diagnostics">
      <strong>Approved Linux diagnostics · preview</strong>
      <p className={styles.muted}>
        Only fixed system info, disk, memory, uptime and service-state checks. No arbitrary
        commands, sudo or changes. Your objective is sent to the saved AI provider to draft a plan;
        results are not automatically sent back to AI.
      </p>
      {error && <p role="alert">{error}</p>}
      {changed && (
        <p role="alert">
          Target or provider changed. This plan cannot be approved. Close and reopen diagnostics for
          the new context.
        </p>
      )}
      {!checked ? (
        <p>Checking diagnostic permissions…</p>
      ) : !available ? (
        <p>Diagnostics are not enabled for this operator and server.</p>
      ) : (
        <>
          {!plan && recent.length > 0 && (
            <details>
              <summary>Recent jobs on this server</summary>
              {recent.map((item) => (
                <button
                  key={item.id}
                  type="button"
                  disabled={busy}
                  onClick={() => {
                    setPlan(item);
                    setConsent(false);
                  }}
                >
                  Open {item.id.slice(0, 8)} · {item.status}
                </button>
              ))}
            </details>
          )}
          <label>
            Diagnostic objective
            <textarea
              aria-label="Diagnostic objective"
              rows={2}
              maxLength={4000}
              disabled={busy || Boolean(plan) || changed}
              value={objective}
              onChange={(e) => setObjective(e.target.value)}
              placeholder="Check disk and memory usage"
            />
          </label>
          {!plan && (
            <button
              type="button"
              disabled={busy || !objective.trim() || changed}
              onClick={() => void perform("propose")}
            >
              Draft diagnostic plan
            </button>
          )}
          {plan && (
            <>
              <p>
                <strong>Target:</strong> {plan.target.label} · <strong>Status:</strong>{" "}
                <span role="status">{plan.status}</span>
              </p>
              <p>
                <strong>SSH identity:</strong> {plan.target.username}@{plan.target.host}:
                {plan.target.port}
              </p>
              <p className={styles.muted}>
                Job ID: {plan.id} · Approval expires{" "}
                {new Date(plan.expiresAt * 1000).toLocaleTimeString()}
              </p>
              <ol>
                {plan.commands.map((command, index) => (
                  <li key={index}>
                    <pre className={styles.code}>{command}</pre>
                  </li>
                ))}
              </ol>
              {plan.status === "pending" && (
                <>
                  <label>
                    <input
                      type="checkbox"
                      disabled={busy || changed}
                      checked={consent}
                      onChange={(e) => setConsent(e.target.checked)}
                    />{" "}
                    I reviewed this Linux target and these exact read-only commands.
                  </label>
                  <button
                    type="button"
                    disabled={busy || changed || !consent}
                    onClick={() => void perform("approve")}
                  >
                    Approve and run once
                  </button>
                </>
              )}
              {(active(plan.status) || plan.status === "pending") && (
                <button
                  type="button"
                  disabled={busy || plan.status === "cancelling"}
                  onClick={() => void perform("cancel")}
                >
                  Request cancellation
                </button>
              )}
              <button type="button" disabled={busy} onClick={() => void perform("refresh")}>
                Refresh job status
              </button>
              {plan.output && (
                <pre aria-label="Diagnostic output" className={styles.code}>
                  {plan.output}
                </pre>
              )}
              {plan.errorCode && <p>{plan.errorCode}</p>}
            </>
          )}
        </>
      )}
      <p className={styles.muted}>
        Closing this window does not cancel a running job; reopen recent jobs to inspect it.
        Cancellation closes the job connection; remote process termination is not guaranteed. Output
        is encrypted in the same NCS database and purged by retention cleanup. Audit contains
        metadata only.
      </p>
      <button type="button" disabled={busy} onClick={onClose}>
        {active(plan?.status) ? "Hide panel (job continues)" : "Close diagnostics"}
      </button>
    </section>
  );
}
