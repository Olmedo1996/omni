// Errors the assignments adapter returns; presentation turns them into messages (spec 0027 §7).

/** The inbox does not exist, or the person may not see its queue (both answer 404). */
export class QueueNotFoundError extends Error {
  constructor() {
    super('queue not found');
    this.name = 'QueueNotFoundError';
  }
}
