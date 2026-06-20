import { useCallback, useEffect, useMemo, useRef } from "react";

/**
 * Guards async state updates so stale or unmounted requests cannot overwrite newer UI state.
 */
export function useRequestGuard() {
  const requestIdRef = useRef(0);
  const mountedRef = useRef(true);

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
      requestIdRef.current += 1;
    };
  }, []);

  const begin = useCallback(() => {
    requestIdRef.current += 1;
    return requestIdRef.current;
  }, []);

  const isCurrent = useCallback(
    (requestId: number) => mountedRef.current && requestId === requestIdRef.current,
    [],
  );

  const runLatest = useCallback(async <T,>(task: () => Promise<T>) => {
    const requestId = begin();
    const value = await task();
    return { requestId, value, isCurrent: isCurrent(requestId) };
  }, [begin, isCurrent]);

  return useMemo(() => ({ begin, isCurrent, runLatest }), [begin, isCurrent, runLatest]);
}
