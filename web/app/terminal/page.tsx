import type { Metadata } from "next";
import Image from "next/image";
import Link from "next/link";

export const metadata: Metadata = { title: "tunnel in your terminal" };

const KEYS: [string, string][] = [
  ["up down", "pick a request"],
  ["enter", "inspect headers and body"],
  ["r", "replay it against your app"],
  ["c", "copy the link"],
  ["s", "show a QR code for your phone"],
  ["q", "quit"],
];

export default function Terminal() {
  return (
    <main className="page">
      <h1>In your terminal.</h1>
      <p className="lead">Every visitor shows up live, with roughly where they are.</p>

      <div className="window">
        <div className="bar" aria-hidden>
          <i />
          <i />
          <i />
        </div>
        <Image src="/terminal.png" alt="The tunnel dashboard in a terminal, listing requests with status, time and visitor location" width={1400} height={760} priority />
      </div>

      <ul className="keys">
        {KEYS.map(([key, what]) => (
          <li key={key}>
            <code>{key}</code> {what}
          </li>
        ))}
      </ul>

      <p className="see">
        <Link href="/">Back to install</Link>
      </p>
    </main>
  );
}
