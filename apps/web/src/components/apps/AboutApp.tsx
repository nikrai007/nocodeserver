"use client";

import { type ReactNode } from "react";
import { ArrowUpRight, Box, Globe, Lock, Server, Zap, type LucideIcon } from "lucide-react";
import { APP_ICON } from "./about-theme";
import { ink } from "./about-theme";

const SOURCE_URL = "https://github.com/nikrai007/nocodeserver";
const SITE_URL = "https://nocodeserver.porteliq.com";
const SITE_LABEL = "nocodeserver.porteliq.com";
const GITHUB_URL = "https://github.com/nikrai007";
const MAIL_URL = "mailto:porteliq@yahoo.com";
const LINKEDIN_URL = "https://www.linkedin.com/in/nikhil-kumar-b19a0515a/";
/** The owner's full lockup, exactly as drawn: frame + portrait + NIKHIL + Porteliq line. */
const LOCKUP_IMAGE = "/brand/porteliq-lockup.png";

const FEATURES: { icon: LucideIcon; title: string; body: string }[] = [
  { icon: Box, title: "Open Source", body: "Built with the community, for the community." },
  { icon: Zap, title: "Simple", body: "Powerful tools without unnecessary complexity." },
  { icon: Server, title: "Cross-Server", body: "Manage every server from one place." },
  { icon: Lock, title: "Your Infrastructure", body: "Your servers. Your data. You stay in control." },
];

export function AboutApp() {
  return (
    <div className="h-full overflow-auto" style={{ color: ink("title") }}>
      <div className="mx-auto w-full max-w-[600px] px-6 pt-7 pb-8">
        <header className="flex items-start gap-3.5">
          {/* The wordmark art is dark ink and disappears on this surface, so the header
              carries the light app icon instead. */}
          <img
            src={APP_ICON}
            alt=""
            aria-hidden
            width={40}
            height={40}
            className="size-10 shrink-0 rounded-[10px]"
            draggable={false}
          />
          <div className="min-w-0 flex-1">
            <h3 className="text-[19px] leading-tight font-semibold tracking-tight">
              NoCode Server
            </h3>
            <p className="mt-1 text-[12.5px] leading-[1.45]" style={{ color: ink("muted") }}>
              Open-source control panel for your servers
            </p>
          </div>
          <span
            className="shrink-0 rounded-full border px-2.5 py-1 text-[10px] font-semibold tracking-[0.12em] uppercase"
            style={{ borderColor: ink("faint"), color: ink("muted") }}
          >
            v1.0
          </span>
        </header>

        <a
          href={SITE_URL}
          target="_blank"
          rel="noreferrer"
          className="group mt-5 flex items-center gap-2.5 rounded-[10px] border px-3.5 py-2.5 text-[12.5px] transition-colors"
          style={{ borderColor: "rgba(255,255,255,0.14)", background: "rgba(255,255,255,0.05)" }}
        >
          <Globe className="size-4 shrink-0" strokeWidth={1.7} style={{ color: ink("muted") }} />
          <span className="min-w-0 flex-1 truncate" style={{ color: ink("body") }}>
            {SITE_LABEL}
          </span>
          <ArrowUpRight
            className="size-4 shrink-0"
            strokeWidth={1.8}
            style={{ color: ink("faint") }}
          />
        </a>

        <section className="mt-6" aria-labelledby="about-owner">
          <h4
            id="about-owner"
            className="text-[10px] font-semibold tracking-[0.18em] uppercase"
            style={{ color: ink("muted") }}
          >
            Built by
          </h4>

          {/* The owner's mark, whole: framed portrait, NIKHIL wordmark and Porteliq line.
              Its near-black backdrop merges into the stone plate, so nothing is cropped. */}
          <div className="ncs-stone mt-2.5 overflow-hidden rounded-[16px]">
            <div className="flex items-start gap-5 p-5">
              <figure className="ncs-lockup shrink-0">
                <img
                  src={LOCKUP_IMAGE}
                  alt="Porteliq Ventures — Nikhil Kumar"
                  width={952}
                  height={1272}
                  className="block h-auto w-[164px] select-none"
                  draggable={false}
                />
              </figure>
              <div className="min-w-0 flex-1 pt-0.5">
                <h5 className="text-[20px] leading-tight font-semibold tracking-tight">
                  Porteliq Ventures
                </h5>
                <p className="mt-1 text-[12.5px] leading-4" style={{ color: ink("muted") }}>
                  Nikhil Kumar · Owner
                </p>
                <p className="mt-3 text-[12.5px] leading-[1.6]" style={{ color: ink("body") }}>
                  An enterprise-grade portal that brings AI and developer utilities into one place —
                  A Portal with Elevated IQ. Built to make technical work faster and easier to run.
                </p>
                <div className="mt-4 flex flex-wrap items-center gap-1.5">
                  <SocialLink href={GITHUB_URL} label="GitHub">
                    <GitHubMark /> GitHub
                  </SocialLink>
                  <SocialLink href={LINKEDIN_URL} label="LinkedIn">
                    <LinkedInMark /> LinkedIn
                  </SocialLink>
                  <SocialLink href={MAIL_URL} label="Email">
                    <MailMark /> Email
                  </SocialLink>
                </div>
              </div>
            </div>
          </div>
        </section>

        <section className="mt-6" aria-label="Highlights">
          <ul className="grid grid-cols-2 gap-px overflow-hidden rounded-[14px] border" style={{ borderColor: "rgba(255,255,255,0.12)", background: "rgba(255,255,255,0.12)" }}>
            {FEATURES.map((feature) => (
              <li key={feature.title} className="flex flex-col gap-1.5 bg-[#1A1B1F] p-3.5">
                <feature.icon
                  className="size-[15px]"
                  strokeWidth={1.7}
                  style={{ color: ink("muted") }}
                />
                <p className="mt-0.5 text-[12.5px] font-medium tracking-tight">{feature.title}</p>
                <p className="text-[11.5px] leading-[1.45]" style={{ color: ink("muted") }}>
                  {feature.body}
                </p>
              </li>
            ))}
          </ul>
        </section>

        <footer
          className="mt-6 flex items-center justify-between gap-3 border-t pt-4"
          style={{ borderColor: "rgba(255,255,255,0.12)" }}
        >
          <p className="text-[11.5px]" style={{ color: ink("faint") }}>
            © Porteliq Ventures
          </p>
          <a
            href={SOURCE_URL}
            target="_blank"
            rel="noreferrer"
            className="inline-flex items-center gap-1.5 text-[12px] transition-opacity hover:opacity-100"
            style={{ color: ink("muted") }}
          >
            View source
            <ArrowUpRight className="size-3.5" strokeWidth={1.8} />
          </a>
        </footer>
      </div>
    </div>
  );
}

function SocialLink({
  href,
  label,
  children,
}: {
  href: string;
  label: string;
  children: ReactNode;
}) {
  return (
    <a
      href={href}
      target="_blank"
      rel="noreferrer"
      aria-label={label}
      className="inline-flex h-7 items-center gap-1.5 rounded-full border px-2.5 text-[11.5px] font-medium transition-colors"
      style={{ borderColor: "rgba(255,255,255,0.18)", background: "rgba(255,255,255,0.07)", color: ink("body") }}
    >
      {children}
    </a>
  );
}

function GitHubMark() {
  return (
    <svg viewBox="0 0 16 16" aria-hidden className="size-3 fill-current">
      <path d="M8 0a8 8 0 0 0-2.5 15.6c.4.07.5-.17.5-.38v-1.3c-2.2.48-2.7-1.05-2.7-1.05-.36-.92-.88-1.17-.88-1.17-.72-.5.05-.49.05-.49.8.06 1.22.83 1.22.83.71 1.22 1.86.87 2.31.66.07-.52.28-.87.5-1.07-1.76-.2-3.62-.88-3.62-3.92 0-.87.31-1.58.82-2.13-.08-.2-.36-1.02.08-2.12 0 0 .67-.22 2.2.82a7.6 7.6 0 0 1 4 0c1.53-1.04 2.2-.82 2.2-.82.44 1.1.16 1.92.08 2.12.51.55.82 1.26.82 2.13 0 3.05-1.86 3.72-3.64 3.92.29.25.54.73.54 1.48v2.2c0 .21.14.46.55.38A8 8 0 0 0 8 0Z" />
    </svg>
  );
}

function LinkedInMark() {
  return (
    <svg viewBox="0 0 16 16" aria-hidden className="size-3 fill-current">
      <path d="M14.8 0H1.2C.5 0 0 .5 0 1.2v13.6C0 15.5.5 16 1.2 16h13.6c.7 0 1.2-.5 1.2-1.2V1.2C16 .5 15.5 0 14.8 0ZM4.7 13.6H2.4V6h2.3v7.6ZM3.6 4.9A1.34 1.34 0 1 1 3.6 2.2a1.34 1.34 0 0 1 0 2.7ZM13.6 13.6h-2.3V9.9c0-.9 0-2-1.2-2s-1.4 1-1.4 1.9v3.8H6.4V6h2.2v1c.3-.6 1.1-1.2 2.2-1.2 2.4 0 2.8 1.6 2.8 3.6v4.2Z" />
    </svg>
  );
}

function MailMark() {
  return (
    <svg
      viewBox="0 0 16 16"
      aria-hidden
      className="size-3 fill-none stroke-current"
      strokeWidth={1.6}
    >
      <rect x="1.5" y="3" width="13" height="10" rx="2" />
      <path d="m2 4 6 4.5L14 4" />
    </svg>
  );
}
