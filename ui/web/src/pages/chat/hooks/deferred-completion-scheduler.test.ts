import { describe, expect, it, vi, beforeEach, afterEach } from "vitest";
import { DeferredCompletionScheduler } from "./deferred-completion-scheduler";

describe("DeferredCompletionScheduler", () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it("delays completion until the quiet period elapses", () => {
    const calls: string[] = [];
    const scheduler = new DeferredCompletionScheduler<string>(250, (value) => {
      calls.push(value);
    });

    scheduler.schedule("run.completed");
    vi.advanceTimersByTime(249);
    expect(calls).toEqual([]);

    vi.advanceTimersByTime(1);
    expect(calls).toEqual(["run.completed"]);
  });

  it("keeps only the latest scheduled value", () => {
    const calls: string[] = [];
    const scheduler = new DeferredCompletionScheduler<string>(250, (value) => {
      calls.push(value);
    });

    scheduler.schedule("first");
    vi.advanceTimersByTime(100);
    scheduler.schedule("second");
    vi.advanceTimersByTime(249);
    expect(calls).toEqual([]);

    vi.advanceTimersByTime(1);
    expect(calls).toEqual(["second"]);
  });

  it("cancels pending completion cleanly", () => {
    const calls: string[] = [];
    const scheduler = new DeferredCompletionScheduler<string>(250, (value) => {
      calls.push(value);
    });

    scheduler.schedule("run.completed");
    scheduler.cancel();
    vi.advanceTimersByTime(500);

    expect(calls).toEqual([]);
  });
});
