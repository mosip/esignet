import { useEffect, useRef } from "react";

export interface StepPollingOptions {
  /** Whether polling should run at all (false stops and clears the timer). */
  enabled: boolean;
  /** Delay between polls in milliseconds; values <= 0 disable polling. */
  intervalMs: number;
  /** Skip ticks while true (e.g. a submit is already in flight). */
  paused?: boolean;
  /** Invoked on every tick. */
  onPoll: () => void;
}

/**
 * Fires `onPoll` every `intervalMs` while `enabled`. The callback and `paused`
 * flag are read through refs so a new render never restarts the timer; only a
 * change to `enabled` or `intervalMs` does.
 */
export default function useStepPolling({
  enabled,
  intervalMs,
  paused = false,
  onPoll,
}: StepPollingOptions): void {
  const onPollRef = useRef(onPoll);
  const pausedRef = useRef(paused);

  // Synced after every render so the running timer sees the latest values
  // without being re-armed.
  useEffect(() => {
    onPollRef.current = onPoll;
    pausedRef.current = paused;
  });

  useEffect(() => {
    if (!enabled || !Number.isFinite(intervalMs) || intervalMs <= 0) {
      return undefined;
    }
    const id = setInterval(() => {
      if (pausedRef.current) return;
      onPollRef.current();
    }, intervalMs);
    return () => clearInterval(id);
  }, [enabled, intervalMs]);
}
