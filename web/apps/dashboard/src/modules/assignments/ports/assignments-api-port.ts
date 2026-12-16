import type { AssignmentQueue, Availability } from '../domain/assignment';

/**
 * What the assignment screens need from the backend (spec 0027 §7). Failures reject with
 * domain/errors.ts, UnauthenticatedError on a 401 and ApiError otherwise.
 */
export interface AssignmentsApiPort {
  getMyAvailability(): Promise<Availability>;
  setMyAvailability(status: Availability): Promise<Availability>;
  getQueue(inboxId: string): Promise<AssignmentQueue>;
}
