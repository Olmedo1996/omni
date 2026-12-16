import type { Availability } from '../../domain/assignment';

const TONES: Record<Availability, string> = {
  online: 'bg-emerald-500',
  busy: 'bg-amber-500',
  offline: 'bg-muted-foreground/50',
};

/** Green online, amber busy, grey offline. Decorative: the status is always written next to it. */
export function AvailabilityDot({ tone }: { tone: Availability }) {
  return <span aria-hidden="true" className={`inline-block size-2 shrink-0 rounded-full ${TONES[tone]}`} />;
}
