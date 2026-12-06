import { useGetMe } from '@omni/api-client';

import { type MeState, toMeState } from '../model/meState';

/** Current user as a view state, plus a retry action. Only place that talks to the backend. */
export function useMe(): { state: MeState; retry: () => void } {
  const query = useGetMe();
  const state = toMeState({
    status: query.status,
    isFetching: query.isFetching,
    response: query.data ? { status: query.data.status, data: query.data.data } : undefined,
  });
  return {
    state,
    retry: () => {
      void query.refetch();
    },
  };
}
