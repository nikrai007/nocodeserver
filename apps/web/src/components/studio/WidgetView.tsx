"use client";
import { useState } from "react";
import type { WidgetBlock, WidgetSpec } from "@/src/lib/widget-spec";
export function WidgetView({ spec }: { spec: WidgetSpec }) {
  return (
    <section className="ncs-app p-5" aria-label="Widget preview">
      <h2 className="ncs-title text-xl font-semibold">{spec.name}</h2>
      <p className="ncs-muted my-3 text-sm">{spec.description}</p>
      <div className="grid gap-3">
        {spec.blocks.map((block, index) => (
          <Block key={`${index}:${JSON.stringify(block)}`} block={block} />
        ))}
      </div>
      <p className="ncs-muted mt-4 text-xs">
        Offline widget · no server or network access. Checklist progress lasts only while this view
        is open.
      </p>
    </section>
  );
}
function Block({ block }: { block: WidgetBlock }) {
  const [checked, setChecked] = useState<number[]>([]);
  return (
    <article className="ncs-card rounded-xl p-4">
      <h3 className="ncs-title mb-2 text-sm font-semibold">{block.label}</h3>
      {block.type === "text" && (
        <p className="whitespace-pre-wrap break-words text-sm">{block.text}</p>
      )}
      {block.type === "metric" && (
        <>
          <p className="text-2xl font-semibold">{block.value}</p>
          <p className="ncs-muted text-xs">Static value · not live telemetry</p>
        </>
      )}
      {block.type === "link" && (
        <a
          href={block.url}
          target="_blank"
          rel="noopener noreferrer"
          className="break-all underline"
        >
          {block.url}
        </a>
      )}
      {block.type === "checklist" && (
        <ul className="space-y-2">
          {block.items?.map((item, index) => (
            <li key={index}>
              <label className="flex items-start gap-2 text-sm">
                <input
                  type="checkbox"
                  checked={checked.includes(index)}
                  onChange={(e) =>
                    setChecked(
                      e.target.checked ? [...checked, index] : checked.filter((i) => i !== index),
                    )
                  }
                />
                {item}
              </label>
            </li>
          ))}
        </ul>
      )}
    </article>
  );
}
