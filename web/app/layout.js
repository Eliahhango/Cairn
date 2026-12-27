import "./globals.css";

export const metadata = {
  title: "Cairn — Build, audit, verify",
  description: "Self-hosted full-stack website generation, security auditing, and approval-gated publishing.",
};

export default function RootLayout({ children }) {
  return (
    <html lang="en">
      <body>{children}</body>
    </html>
  );
}
