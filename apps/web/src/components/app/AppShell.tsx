"use client";

import { Desktop } from "@/src/components/desktop/Desktop";
import { AppearanceEffects } from "@/src/lib/appearance";
import { RuntimeProvider } from "@/src/lib/runtime";
import { SessionProvider } from "@/src/lib/session";
import { ThemeProvider } from "@/src/lib/theme";
import { WallpaperProvider } from "@/src/lib/wallpaper";
import { HostedAuthBoundary } from "@/src/components/app/HostedAuthBoundary";
import { useEffect } from "react";
import { configureHostedPWA } from "@/src/lib/hosted-pwa";

export function AppShell() {
  return (
    <RuntimeProvider>
      <HostedPWA />
      <HostedAuthBoundary>
        <ThemeProvider>
          <AppearanceEffects />
          <WallpaperProvider>
            <SessionProvider>
              <AppScreens />
            </SessionProvider>
          </WallpaperProvider>
        </ThemeProvider>
      </HostedAuthBoundary>
    </RuntimeProvider>
  );
}

function HostedPWA() {
  useEffect(() => { void configureHostedPWA().catch(() => {}); }, []);
  return null;
}

function AppScreens() {
  return (
    <div className="h-dvh w-full">
      <Desktop />
    </div>
  );
}
