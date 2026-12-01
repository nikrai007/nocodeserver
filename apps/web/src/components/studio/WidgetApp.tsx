"use client";
import { useEffect, useState } from "react";
import { aiFetch } from "@/src/lib/ai";
import { parseWidget, type WidgetSpec } from "@/src/lib/widget-spec";
import { WidgetView } from "./WidgetView";
export function WidgetApp({ id }: { id?: string }) {
  const [spec, setSpec] = useState<WidgetSpec | null>(null);
  const [error, setError] = useState("");
  useEffect(() => {
    const abort = new AbortController();
    if (id)
      void aiFetch(`widgets/${encodeURIComponent(id)}`, { signal: abort.signal })
        .then((r) => r.json())
        .then((item) => {
          if (!abort.signal.aborted) setSpec(parseWidget(JSON.stringify(item.spec)));
        })
        .catch(() => {
          if (!abort.signal.aborted)
            setError("Widget unavailable. It may have been removed, or AI access is unavailable.");
        });
    return () => abort.abort();
  }, [id]);
  return (
    <div className="ncs-app h-full overflow-auto">
      {error ? (
        <p role="alert" className="p-5">
          {error}
        </p>
      ) : spec ? (
        <WidgetView spec={spec} />
      ) : (
        <p className="p-5">Loading widget…</p>
      )}
    </div>
  );
}
