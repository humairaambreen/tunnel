import type { Msg } from "./types";
import type { Subscription } from "./store";

/**
 * The CLI uploads an answer in several pieces at once, so they can arrive
 * out of order. This hands them back strictly by sequence number.
 */
export class Ordered {
  private pending = new Map<number, Msg>();
  private want = 0;
  private finished = false;

  constructor(private sub: Subscription) {}

  /** The next piece in order, or null on timeout or when the answer is complete. */
  async next(timeoutMs: number): Promise<Msg | null> {
    if (this.finished) return null;
    const deadline = Date.now() + timeoutMs;

    for (;;) {
      const ready = this.pending.get(this.want);
      if (ready) {
        this.pending.delete(this.want++);
        if (ready.last) this.finished = true;
        return ready;
      }
      const left = deadline - Date.now();
      if (left <= 0) return null;
      const msg = await this.sub.next(left);
      if (!msg) return null;
      this.pending.set(msg.seq, msg);
    }
  }

  get done() {
    return this.finished;
  }

  close() {
    this.sub.close();
  }
}
