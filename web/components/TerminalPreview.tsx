/** What the dashboard looks like. Static on purpose: it is a picture of the real thing. */

interface Row {
  time: string;
  method: string;
  path: string;
  status: number;
  took: string;
  from: string;
}

const ROWS: Row[] = [
  { time: "14:02:11", method: "GET", path: "/", status: 200, took: "8ms", from: "Lahore, PK" },
  { time: "14:02:11", method: "GET", path: "/static/app.js", status: 200, took: "3ms", from: "Lahore, PK" },
  { time: "14:02:14", method: "POST", path: "/api/login", status: 401, took: "21ms", from: "Berlin, DE" },
  { time: "14:02:19", method: "GET", path: "/api/users?page=2", status: 200, took: "34ms", from: "Austin, US" },
  { time: "14:02:23", method: "GET", path: "/api/report", status: 500, took: "142ms", from: "Berlin, DE" },
];

export function TerminalPreview({ host }: { host: string }) {
  return (
    <div className="terminal" aria-label="Example of the terminal dashboard">
      <div className="head">
        <span>tunnel</span>
        <span className="live">● online</span>
      </div>
      <div className="url">{host}/love</div>
      <div className="dim">forwarding to http://localhost:3000</div>
      <div className="stats dim">
        requests <b>5</b> &nbsp;&nbsp; errors <b>1</b> &nbsp;&nbsp; avg <b>42ms</b>
      </div>
      {ROWS.map((row, i) => (
        <div className="row" key={i}>
          <span className="time dim">{row.time}</span>
          <span className="method">{row.method}</span>
          <span className="path">{row.path}</span>
          <span className={`s${Math.floor(row.status / 100)}`}>{row.status}</span>
          <span className="took">{row.took}</span>
          <span className="from">{row.from}</span>
        </div>
      ))}
      <div className="dim" style={{ marginTop: 14 }}>
        ↑↓ select &nbsp; enter inspect &nbsp; r replay &nbsp; c copy link &nbsp; s phone qr &nbsp; q quit
      </div>
    </div>
  );
}
