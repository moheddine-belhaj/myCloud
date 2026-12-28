import { GeistMono } from "geist/font/mono";
import { GeistSans } from "geist/font/sans";
import type { Metadata, Viewport } from "next";
import type { ReactNode } from "react";
import { Cursor } from "@/ui";
import "./globals.css";

export const metadata: Metadata = {
  title: { default: "MyCloud", template: "%s · MyCloud" },
  description: "Deploy from Git, wire in Postgres, and watch your app go live on its own subdomain.",
};

export const viewport: Viewport = { themeColor: "#07070a", colorScheme: "dark" };

// RootLayout sets the fonts (bundled with the site, nothing loads from other hosts), the dark theme and
// the custom cursor.
export default function RootLayout({ children }: { children: ReactNode }) {
  return (
    <html lang="en" className={`${GeistSans.variable} ${GeistMono.variable}`}>
      <body className="min-h-dvh bg-bg font-sans text-fg">
        {children}
        <Cursor />
      </body>
    </html>
  );
}
