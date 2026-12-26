// Errors the reminders adapter returns; presentation turns them into messages (spec 0052 §7).

class ReminderError extends Error {
  constructor(name: string, message: string) {
    super(message);
    this.name = name;
  }
}

export class ReminderNotFoundError extends ReminderError {
  constructor() {
    super('ReminderNotFoundError', 'not found');
  }
}
/** 20 pending per person and conversation, or 500 per person. */
export class ReminderLimitError extends ReminderError {
  constructor() {
    super('ReminderLimitError', 'too many reminders');
  }
}
/** The person chosen does not see the conversation. */
export class ReminderPersonError extends ReminderError {
  constructor() {
    super('ReminderPersonError', 'person cannot see the conversation');
  }
}

export interface FieldError {
  field: string;
  code: string;
}

export class ReminderValidationError extends ReminderError {
  constructor(readonly fields: FieldError[]) {
    super('ReminderValidationError', 'validation failed');
  }
}
