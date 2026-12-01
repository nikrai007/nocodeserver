export type WidgetBlock = {
  type: "text" | "metric" | "checklist" | "link";
  label: string;
  text?: string;
  value?: string;
  items?: string[];
  url?: string;
};
export type WidgetSpec = { version: 1; name: string; description: string; blocks: WidgetBlock[] };
export type InstalledWidget = { id: string; revision: string; spec: WidgetSpec };
function object(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}
function text(value: unknown, max: number) {
  return typeof value === "string" && new TextEncoder().encode(value).length <= max;
}
function keys(value: Record<string, unknown>, allowed: string[]) {
  return Object.keys(value).every((key) => allowed.includes(key));
}
export function parseWidget(raw: string): WidgetSpec {
  if (new TextEncoder().encode(raw).length > 32000) throw new Error("Widget must be under 32 KB.");
  const spec: unknown = JSON.parse(raw);
  if (
    !object(spec) ||
    !keys(spec, ["version", "name", "description", "blocks"]) ||
    spec.version !== 1 ||
    !text(spec.name, 80) ||
    !(spec.name as string).trim() ||
    !text(spec.description, 300) ||
    !Array.isArray(spec.blocks) ||
    spec.blocks.length < 1 ||
    spec.blocks.length > 16
  )
    throw new Error("Use a named version 1 widget with 1–16 blocks.");
  for (const block of spec.blocks) {
    if (!object(block) || !text(block.label, 100)) throw new Error("Every block needs a label.");
    const base = ["type", "label"];
    if (block.type === "text" && keys(block, [...base, "text"]) && text(block.text, 4000)) continue;
    if (block.type === "metric" && keys(block, [...base, "value"]) && text(block.value, 100))
      continue;
    if (
      block.type === "checklist" &&
      keys(block, [...base, "items"]) &&
      Array.isArray(block.items) &&
      block.items.length > 0 &&
      block.items.length <= 20 &&
      block.items.every((item) => text(item, 200))
    )
      continue;
    if (block.type === "link" && keys(block, [...base, "url"]) && text(block.url, 2048)) {
      const url = new URL(block.url as string);
      if (["https:", "http:"].includes(url.protocol) && !url.username && !url.password) continue;
    }
    throw new Error(
      "Unsupported block or fields. Use text, metric, checklist or HTTP(S) link blocks only.",
    );
  }
  return spec as WidgetSpec;
}
export const exampleWidget: WidgetSpec = {
  version: 1,
  name: "Deployment checklist",
  description: "A manual checklist; no commands run automatically.",
  blocks: [
    {
      type: "checklist",
      label: "Before deployment",
      items: ["Review changes", "Confirm backup", "Check service health"],
    },
    {
      type: "text",
      label: "Reminder",
      text: "Run reviewed commands in NCS Terminal. This widget cannot access your server.",
    },
  ],
};
