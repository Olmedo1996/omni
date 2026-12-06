import { useMe } from '../api/useMe';
import { MeCard } from '../ui/MeCard';

export function MeContainer() {
  const { state, retry } = useMe();
  return <MeCard state={state} onRetry={retry} />;
}
