/** A visitor's request, queued for the CLI to replay against the local app. */
export interface Job {
  id: string;
  method: string;
  /** Path and query as the local app should see it, e.g. "/api/users?x=1". */
  path: string;
  headers: [string, string][];
  /** Request body, base64. Empty when there is none. */
  body: string;
  /** When the visitor asked, so stale jobs can be dropped. */
  at: number;
  /** Where the visitor is, from Vercel's geo headers. Shown in the CLI; never sent to the app. */
  from?: { ip: string; country?: string; region?: string; city?: string };
}

/**
 * One piece of the app's answer, published back to the waiting visitor.
 * The first piece (seq 0) carries the status and headers.
 */
export interface Msg {
  seq: number;
  last?: boolean;
  head?: { status: number; headers: [string, string][] };
  /** Body bytes, base64. */
  data?: string;
}
