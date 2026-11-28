import type { ReactNode } from "react";
import "./globals.css";

export const metadata = { title: "Clara console", description: "Clara dual-pane" };

export default function RootLayout({ children }: { children: ReactNode }) {
  return (
    <html lang="en">
      <body>{children}</body>
    </html>
  );
}
