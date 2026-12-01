"use client";
import { useState } from "react";
import { browserURL } from "@/src/lib/browser-url";
import styles from "@/src/components/ai/ai.module.css";
export function BrowserApp() {
  const [address, setAddress] = useState("");
  const [history, setHistory] = useState<string[]>([]);
  const [index, setIndex] = useState(-1);
  const [reload, setReload] = useState(0);
  const [error, setError] = useState("");
  const url = history[index];
  function go() {
    try {
      const next = browserURL(address, window.location.origin);
      const entries = [...history.slice(0, index + 1), next].slice(-50);
      setHistory(entries);
      setIndex(entries.length - 1);
      setAddress(next);
      setError("");
    } catch (err) {
      setError(err instanceof Error ? err.message : "Enter a valid web address.");
    }
  }
  function move(next: number) {
    setIndex(next);
    setAddress(history[next]);
    setError("");
  }
  return (
    <section className={styles.app} aria-label="NCS Browser">
      <form
        className={styles.toolbar}
        onSubmit={(e) => {
          e.preventDefault();
          go();
        }}
      >
        <div className={styles.actions}>
          <button
            type="button"
            aria-label="Previous address"
            disabled={index < 1}
            onClick={() => move(index - 1)}
          >
            Back
          </button>
          <button
            type="button"
            aria-label="Next address"
            disabled={index < 0 || index >= history.length - 1}
            onClick={() => move(index + 1)}
          >
            Forward
          </button>
          <button type="button" disabled={!url} onClick={() => setReload(reload + 1)}>
            Reload
          </button>
        </div>
        <label style={{ flex: 1, minWidth: 180 }}>
          Web address
          <input
            aria-label="Web address"
            value={address}
            onChange={(e) => setAddress(e.target.value)}
            placeholder="https://example.com"
            maxLength={2048}
          />
        </label>
        <button type="submit">Go</button>
        {url && (
          <a
            href={url}
            target="_blank"
            rel="noopener noreferrer"
            className="ncs-selected rounded-md px-3 py-2"
          >
            Open in browser
          </a>
        )}
      </form>
      {error && (
        <p role="alert" className={styles.notice}>
          {error}
        </p>
      )}
      <p className={styles.notice}>
        External web preview. Some sites block embedding or sign-in; use Open in browser. The
        address bar tracks addresses you enter, not links followed inside a site. No access to NCS
        servers or credentials is granted.
      </p>
      {url ? (
        <iframe
          key={`${url}:${reload}`}
          title="External web preview"
          src={url}
          sandbox="allow-scripts allow-forms"
          referrerPolicy="no-referrer"
          allow="camera 'none'; microphone 'none'; geolocation 'none'; clipboard-read 'none'; clipboard-write 'none'"
          style={{ flex: 1, minHeight: 240, width: "100%", border: 0, background: "var(--app-bg)" }}
        />
      ) : (
        <div className={styles.empty}>
          <h2>Browse alongside your workspace</h2>
          <p>
            Enter an address above. This preview runs on your device, not on the connected server.
          </p>
        </div>
      )}
    </section>
  );
}
