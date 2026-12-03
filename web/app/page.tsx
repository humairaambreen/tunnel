import Link from "next/link";
import { Anatomy } from "@/components/Anatomy";
import { CopyButton } from "@/components/CopyButton";
import { Install } from "@/components/Install";

const RUN = ["tunnel 3000", "tunnel 3000 love"];

export default function Home() {
  return (
    <main className="page">
      <h1>Share your localhost.</h1>
      <p className="lead">One command gives your local app a public link.</p>

      <Anatomy />

      <Install />

      <p className="then">Then run it on any port:</p>
      {RUN.map((command) => (
        <div className="command" key={command}>
          <code>{command}</code>
          <CopyButton text={command} />
        </div>
      ))}

      <p className="see">
        <Link href="/terminal">Click here</Link> to see how it looks in your terminal.
      </p>

      <footer>
        Open source, GPL-3.0. <a href="https://github.com/humairaambreen/tunnel">GitHub</a>
      </footer>
    </main>
  );
}
