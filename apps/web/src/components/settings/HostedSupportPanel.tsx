"use client";

import { useEffect, useId, useRef, useState, type FormEvent } from "react";
import { apiRequest, ApiError } from "@/src/lib/api/client";
import { hostedAuthEnabled } from "@/src/lib/hosted-auth";

type Status = { id: string; createdAt: number; disabledAt: number | null };
type Contact = { id: string; email: string; name: string; emailVerifiedAt: number | null; updatedAt: number };
const unavailable = "Account status is unavailable. Check the ID and your support access.";

export function HostedSupportPanel() {
  return hostedAuthEnabled() ? <SupportLookup /> : null;
}

function SupportLookup() {
  const inputId = useId();
  const noticeId = useId();
  const [accountId, setAccountId] = useState("");
  const [status, setStatus] = useState<Status | null>(null);
  const [contact, setContact] = useState<Contact | null>(null);
  const [busy, setBusy] = useState(false);
  const [contactBusy, setContactBusy] = useState(false);
  const [error, setError] = useState("");
  const [contactError, setContactError] = useState("");
  const pending = useRef<AbortController | null>(null);
  const contactPending = useRef<AbortController | null>(null);
  useEffect(() => () => { pending.current?.abort(); contactPending.current?.abort(); }, []);

  function clearContact() {
    contactPending.current?.abort();
    setContact(null); setContactError(""); setContactBusy(false);
  }

  async function lookup(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    pending.current?.abort();
    clearContact();
    const controller = new AbortController();
    pending.current = controller;
    setStatus(null); setError(""); setBusy(false);
    if (!accountId || accountId === "." || accountId === ".." || accountId !== accountId.trim() || accountId.includes("/") || /[\u0000-\u001f\u007f-\u009f]/.test(accountId) || new TextEncoder().encode(accountId).length > 255) {
      setError("Enter an exact internal account ID, without spaces at the edges.");
      return;
    }
    setBusy(true);
    try {
      const result = await apiRequest<Status>(`/api/support/users/${encodeURIComponent(accountId)}`, { signal: controller.signal });
      if (controller.signal.aborted) return;
      if (result.id !== accountId || !Number.isFinite(result.createdAt) || !(result.disabledAt === null || Number.isFinite(result.disabledAt))) throw new Error("Invalid status response");
      setStatus(result);
    } catch (failure) {
      if (controller.signal.aborted) return;
      if (failure instanceof ApiError && (failure.status === 403 || failure.status === 404)) setError(unavailable);
      else if (!(failure instanceof ApiError && failure.status === 401)) setError("Support lookup is unavailable. Please retry.");
    } finally {
      if (!controller.signal.aborted) setBusy(false);
    }
  }

  async function loadContact() {
    if (!status || status.id !== accountId || contactBusy) return;
    contactPending.current?.abort();
    const controller = new AbortController();
    contactPending.current = controller;
    setContact(null); setContactError(""); setContactBusy(true);
    try {
      const result = await apiRequest<Contact>(`/api/support/users/${encodeURIComponent(accountId)}/contact`, { signal: controller.signal });
      if (controller.signal.aborted) return;
      if (result.id !== accountId || typeof result.email !== "string" || typeof result.name !== "string" || !(result.emailVerifiedAt === null || Number.isFinite(result.emailVerifiedAt)) || !Number.isFinite(result.updatedAt)) throw new Error("Invalid contact response");
      setContact(result);
    } catch (failure) {
      if (controller.signal.aborted) return;
      if (failure instanceof ApiError && (failure.status === 403 || failure.status === 404)) setContactError(unavailable);
      else if (!(failure instanceof ApiError && failure.status === 401)) setContactError("Contact lookup is unavailable. Please retry.");
    } finally {
      if (!controller.signal.aborted) setContactBusy(false);
    }
  }

  return <section className="ncs-card mt-6 max-w-2xl space-y-3 rounded-[14px] p-4" aria-label="Support account lookup">
    <h4 className="font-medium ncs-title">Support account lookup</h4>
    <p id={noticeId} className="text-sm ncs-muted">An operator-granted support role is required. Successful lookups are audited, including verified contact reads. Only account status and the verified contact you request are shown; support never receives keys, files, chat or terminal access.</p>
    <form onSubmit={event => void lookup(event)} className="flex flex-col gap-2 sm:flex-row sm:items-end">
      <div className="min-w-0 flex-1">
        <label htmlFor={inputId} className="mb-1 block text-sm">Exact internal account ID</label>
        <input id={inputId} value={accountId} onChange={event => { pending.current?.abort(); clearContact(); setAccountId(event.target.value); setStatus(null); setError(""); setBusy(false); }} required maxLength={255} autoComplete="off" spellCheck={false} aria-describedby={noticeId} className="w-full rounded-md border bg-transparent px-3 py-2 text-sm outline-none focus-visible:ring-2 focus-visible:ring-current" />
      </div>
      <button type="submit" className="rounded-md border px-3 py-2 text-sm focus-visible:ring-2 focus-visible:ring-current">Look up status</button>
    </form>
    {busy && <p role="status" className="text-sm ncs-muted">Looking up account status…</p>}
    {error && <p role="alert" className="text-sm">{error}</p>}
    {status && <dl aria-label="Account status" className="grid grid-cols-1 gap-1 text-sm sm:grid-cols-[auto_1fr] sm:gap-x-4">
      <dt className="font-medium">Account ID</dt><dd className="break-all">{status.id}</dd>
      <dt className="font-medium">Status</dt><dd>{status.disabledAt === null ? "Active" : "Disabled"}</dd>
      <dt className="font-medium">Created</dt><dd>{new Date(status.createdAt * 1000).toLocaleString()}</dd>
      {status.disabledAt !== null && <><dt className="font-medium">Disabled</dt><dd>{new Date(status.disabledAt * 1000).toLocaleString()}</dd></>}
    </dl>}
    {status && status.id === accountId && <button type="button" className="rounded-md border px-3 py-2 text-sm focus-visible:ring-2 focus-visible:ring-current disabled:opacity-60" disabled={contactBusy} onClick={() => void loadContact()}>Show verified contact</button>}
    {contactBusy && <p role="status" className="text-sm ncs-muted">Loading verified contact…</p>}
    {contactError && <p role="alert" className="text-sm">{contactError}</p>}
    {contact && <dl aria-label="Verified support contact" className="grid grid-cols-1 gap-1 text-sm sm:grid-cols-[auto_1fr] sm:gap-x-4">
      <dt className="font-medium">Verified email</dt><dd className="break-all">{contact.email || "No verified contact on file"}</dd>
      {contact.name && <><dt className="font-medium">Name</dt><dd className="break-all">{contact.name}</dd></>}
      {contact.updatedAt > 0 && <><dt className="font-medium">Contact captured</dt><dd>{new Date(contact.updatedAt * 1000).toLocaleString()}</dd></>}
    </dl>}
  </section>;
}
