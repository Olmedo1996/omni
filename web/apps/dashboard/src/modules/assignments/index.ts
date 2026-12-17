// Public API of the assignments module (spec 0027): app/ and other modules import only from here.
export type { Availability, WaitingReason } from './domain/assignment';
export { isWaitingReason } from './domain/assignment';
export { AvailabilityDot } from './presentation/components/availability-dot';
export {
  type AvailabilityChoice,
  useAvailabilityChoice,
  useAvailabilityCommands,
} from './presentation/hooks/availability';
export { AssignmentQueueSection } from './presentation/lazy-parts';
