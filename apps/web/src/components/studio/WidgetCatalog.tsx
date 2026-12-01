"use client";
import { useEffect, useState } from "react";
import { aiFetch } from "@/src/lib/ai";
import type { InstalledWidget } from "@/src/lib/widget-spec";
import { useWindowManager } from "@/src/components/window/window-context";
export function WidgetCatalog({ query = "" }: { query?: string }) {
  const { openWindow } = useWindowManager();
  const [items, setItems] = useState<InstalledWidget[]>([]);
  const [error, setError] = useState("");
  useEffect(() => {
    let abort: AbortController;
    const load = () => {
      abort?.abort();
      abort = new AbortController();
      const current = abort;
      void aiFetch("widgets", { signal: current.signal })
        .then((r) => r.json())
        .then((data) => {
          if (!current.signal.aborted) {
            setItems(data.widgets || []);
            setError("");
          }
        })
        .catch(() => {
          if (!current.signal.aborted)
            setError("Installed widgets unavailable. Open App Studio to check access.");
        });
    };
    load();
    window.addEventListener("ncs-widgets-changed", load);
    return () => {
      abort?.abort();
      window.removeEventListener("ncs-widgets-changed", load);
    };
  }, []);
  return (
    <section
      className="mt-6 border-t border-[var(--app-border)] pt-4"
      aria-label="Installed widgets"
    >
      <h3 className="ncs-title mb-2 text-sm font-semibold">Your widgets</h3>
      {error && <p className="ncs-muted text-xs">{error}</p>}
      {!error && !items.length && (
        <p className="ncs-muted text-xs">Create and install a widget in App Studio.</p>
      )}
      <div className="flex flex-wrap gap-3">
        {items
          .filter((item) => item.spec.name.toLowerCase().includes(query.toLowerCase()))
          .map((item) => (
            <button
              type="button"
              key={item.id}
              className="ncs-card rounded-xl p-4 text-sm"
              onClick={() =>
                openWindow("widget", { widgetId: item.id, widgetName: item.spec.name })
              }
            >
              {item.spec.name}
            </button>
          ))}
      </div>
    </section>
  );
}
