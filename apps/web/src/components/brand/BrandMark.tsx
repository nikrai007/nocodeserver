"use client";

import { BRAND_TAGLINE } from "@/src/data/brand";

type BrandMarkProps = {
  size?: number;
  className?: string;
  /** Show "NoCode Server" text beside the mark */
  withWordmark?: boolean;
  wordmarkClassName?: string;
  alt?: string;
};

/**
 * Canonical NoCode Server brand mark (shared web + desktop UI).
 * Asset source of truth: branding/nocodeserver-icon-1024.png
 */
export function BrandMark({
  size = 28,
  className = "",
  withWordmark = false,
  wordmarkClassName = "font-semibold tracking-tight",
  alt = "NoCode Server",
}: BrandMarkProps) {
  return (
    <span className={`inline-flex items-center gap-2 ${className}`}>
      {/* eslint-disable-next-line @next/next/no-img-element */}
      <img
        src="/brand/nocodeserver-mark-v3.png"
        width={Math.round(size * 1.19)}
        height={size}
        alt={alt}
        className="shrink-0 object-contain drop-shadow-[0_2px_5px_rgba(0,0,0,0.28)]"
        draggable={false}
      />
      {withWordmark ? <span className={wordmarkClassName}>NoCode Server</span> : null}
    </span>
  );
}

export function BrandSignature({ className = "" }: { className?: string }) {
  return (
    <div className={`flex flex-col items-end gap-2 ${className}`}>
      <BrandMark size={52} />
      <p className="whitespace-nowrap text-right text-[11px] font-medium leading-4 tracking-[0.025em] text-[#d2ddc8] [text-shadow:0_1px_8px_rgba(0,0,0,0.9)]">
        {BRAND_TAGLINE}
      </p>
    </div>
  );
}
