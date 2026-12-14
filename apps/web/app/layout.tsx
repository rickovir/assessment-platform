import type { Metadata } from "next";
import { Geist, Geist_Mono } from "next/font/google";
import type { ReactNode } from "react";
import { SITE } from "@/features/marketing/content";
import { themeScript } from "@/features/theme/theme-script";
import { Providers } from "./providers";
import "./globals.css";

// Self-hosted at build time by next/font: no request to Google at runtime.
const geistSans = Geist({ subsets: ["latin"], display: "swap", variable: "--font-geist-sans" });
const geistMono = Geist_Mono({ subsets: ["latin"], display: "swap", variable: "--font-geist-mono" });

export const metadata: Metadata = {
  metadataBase: new URL(SITE.url),
  title: { default: "Assessment Platform", template: "%s · Assessment Platform" },
  description: "Screen engineers with auto-graded coding tests.",
};

export default function RootLayout({ children }: { children: ReactNode }) {
  return (
    // data-theme is set by themeScript before hydration, so React must not warn about it.
    <html lang="en" className={`${geistSans.variable} ${geistMono.variable}`} suppressHydrationWarning>
      <head>
        <script dangerouslySetInnerHTML={{ __html: themeScript }} />
      </head>
      <body className="min-h-dvh">
        <Providers>{children}</Providers>
      </body>
    </html>
  );
}
