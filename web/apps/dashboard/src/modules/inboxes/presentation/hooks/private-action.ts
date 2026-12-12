import { useCallback, useRef, useState } from 'react';

/**
 * Runs an action whose input holds secrets (credentials). Unlike `useMutation`, it keeps neither
 * the input nor the result: only whether it is running and the error. `run` hands back the
 * outcome so the caller can react at once; the error is also kept to be shown. Nothing of it reaches the
 * TanStack Query cache or any state that outlives the call.
 */
export interface Outcome<R> {
  value?: R;
  error?: unknown;
}

export function usePrivateAction<Args extends unknown[], R>(action: (...args: Args) => Promise<R>) {
  const [pending, setPending] = useState(false);
  const [error, setError] = useState<unknown>(undefined);
  const latest = useRef(action);
  latest.current = action;

  const run = useCallback(async (...args: Args): Promise<Outcome<R>> => {
    setPending(true);
    setError(undefined);
    try {
      return { value: await latest.current(...args) };
    } catch (err) {
      setError(err);
      return { error: err };
    } finally {
      setPending(false);
    }
  }, []);
  const reset = useCallback(() => setError(undefined), []);
  return { run, pending, error, reset };
}
