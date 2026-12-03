import { Install } from "@/components/Install";
import { NameChecker } from "@/components/NameChecker";
import { TerminalPreview } from "@/components/TerminalPreview";

const STEPS = [
  ["Your computer connects out to this site.", "Nothing to open on your router or firewall."],
  ["Someone opens your link.", "The request is handed to your computer."],
  ["Your app answers.", "The reply goes straight back. Nothing is stored."],
];

export default function Home() {
  return (
    <main className="page">
      <h1>
        Share your localhost.
      </h1>
      <p className="lead">One command gives your local app a public link.</p>

      <Install />

      <section className="section">
        <h2>Pick your link</h2>
        <p className="note">
          Type a name to see if it is free. Names belong to you while your tunnel is open, and go back to
          everyone when you close it or leave it unused for two hours.
        </p>
        <NameChecker />
      </section>

      <section className="section">
        <h2>What you see</h2>
        <p className="note">
          Every visitor shows up live with where they are. Select a request to inspect it, or press r to
          run it against your app again.
        </p>
        <TerminalPreview host="mytunnel.vercel.app" />
      </section>

      <section className="section">
        <h2>How it works</h2>
        <ol className="steps">
          {STEPS.map(([title, rest], i) => (
            <li key={title}>
              <span className="n">{i + 1}</span>
              <span>
                <strong>{title}</strong> {rest}
              </span>
            </li>
          ))}
        </ol>
      </section>

      <footer>
        Open source, GPL-3.0. <a href="https://github.com/humairaambreen/tunnel">GitHub</a>
      </footer>
    </main>
  );
}
