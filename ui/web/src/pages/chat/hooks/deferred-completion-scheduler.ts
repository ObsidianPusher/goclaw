export type DeferredCompletionHandler<T> = (value: T) => void;

/**
 * Small utility that delays a terminal event until the stream has a short
 * quiet period. This protects the UI from out-of-order "completed" events
 * landing just before the final chunk(s).
 */
export class DeferredCompletionScheduler<T> {
  private handler: DeferredCompletionHandler<T>;
  private timer: ReturnType<typeof setTimeout> | null = null;
  private pending: T | undefined;

  constructor(
    private readonly delayMs: number,
    handler: DeferredCompletionHandler<T>,
  ) {
    this.handler = handler;
  }

  setHandler(handler: DeferredCompletionHandler<T>): void {
    this.handler = handler;
  }

  schedule(value: T): void {
    this.pending = value;
    if (this.timer !== null) {
      clearTimeout(this.timer);
    }
    this.timer = setTimeout(() => {
      const pending = this.pending;
      this.pending = undefined;
      this.timer = null;
      if (pending !== undefined) {
        this.handler(pending);
      }
    }, this.delayMs);
  }

  cancel(): void {
    if (this.timer !== null) {
      clearTimeout(this.timer);
      this.timer = null;
    }
    this.pending = undefined;
  }
}

