"use client";
import { Sparkles } from "lucide-react";
import { useWindowManager } from "@/src/components/window/window-context";

export function ConnectAIButton({ compact = false }: { compact?: boolean }) {
  const { openWindow } = useWindowManager();
  return (
    <button
      type="button"
      onClick={() => openWindow("ai")}
      aria-label="NCS AI"
      title="NCS AI"
      className="inline-flex shrink-0 items-center gap-1 rounded-lg border border-current/20 px-2 py-1 text-xs hover:opacity-80 focus-visible:outline-2 focus-visible:outline-offset-2"
    >
      <Sparkles size={14} aria-hidden />
      {!compact && <span className="hidden sm:inline">NCS AI</span>}
    </button>
  );
}
