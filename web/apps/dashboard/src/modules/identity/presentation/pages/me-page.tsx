import { MeCard } from '../components/me-card';
import { useCurrentUser } from '../hooks/queries/use-current-user';
import { toMeState } from '../view-models/me-state';

/** Page = connects hooks with presentational components. Components stay props-only. */
export function MePage() {
  const query = useCurrentUser();
  const state = toMeState({ status: query.status, isFetching: query.isFetching, user: query.data });
  return (
    <MeCard
      state={state}
      onRetry={() => {
        void query.refetch();
      }}
    />
  );
}
