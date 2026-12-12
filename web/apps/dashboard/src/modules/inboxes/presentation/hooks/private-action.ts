import { useCallback, useRef, useState } from 'react';

/**
 * Runs an action whose input holds secrets (credentials). Unlike `useMutation`, it keeps neither
 * the input nor the result: only whether it is running and the error. Nothing of it reaches the
 * TanStack Query cache or any state that outlives the call.
 */
export function usePrivateAction<Args extends unknown[], R>(action: (...args: Args) => Promise<R>) {
  const [pending, setPending] = useState(false);
  const [error, setError] = useState<unknown>(undefined);
  const latest = useRef(action);
  latest.current = action;

  const run = useCallback(async (...args: Args): Promise<R | undefined> => {
    setPending(true);
    setError(undefined);
    try {
      return await latest.current(...args);
    } catch (err) {
      setError(err);
      return undefined;
    } finally {
      setPending(false);
    }
  }, []);
  const reset = useCallback(() => setError(undefined), []);
  return { run, pending, error, reset };
}
