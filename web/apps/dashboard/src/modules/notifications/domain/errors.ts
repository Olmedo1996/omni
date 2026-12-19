// Errors the notifications adapter returns; presentation turns them into messages.

class NotificationsError extends Error {
  constructor(name: string, message: string) {
    super(message);
    this.name = name;
  }
}

export class NoticeNotFoundError extends NotificationsError {
  constructor() {
    super('NoticeNotFoundError', 'not found');
  }
}

/** The server has no VAPID keys: browser pushes are off (spec 0030 §4). */
export class PushNotConfiguredError extends NotificationsError {
  constructor() {
    super('PushNotConfiguredError', 'push not configured');
  }
}

/** The browser gave an endpoint the server does not accept. */
export class PushEndpointRejectedError extends NotificationsError {
  constructor() {
    super('PushEndpointRejectedError', 'push endpoint rejected');
  }
}
