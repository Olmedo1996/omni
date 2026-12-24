// Errors the identity use cases can return. Adapters translate HTTP status + problem code into
// these; presentation turns them into messages. No HTTP details leak past the adapter.

/** Wrong email or password. */
export class InvalidCredentialsError extends Error {
  constructor() {
    super('invalid credentials');
    this.name = 'InvalidCredentialsError';
  }
}

/** The account exists but its email is not confirmed yet. */
export class EmailNotVerifiedError extends Error {
  constructor() {
    super('email not verified');
    this.name = 'EmailNotVerifiedError';
  }
}

/** Too many attempts; try again after retryAfterSeconds. */
export class RateLimitedError extends Error {
  readonly retryAfterSeconds: number;

  constructor(retryAfterSeconds: number) {
    super(`rate limited for ${retryAfterSeconds}s`);
    this.name = 'RateLimitedError';
    this.retryAfterSeconds = retryAfterSeconds;
  }
}

/** The link (verification or reset) is invalid, used or expired. */
export class InvalidTokenError extends Error {
  constructor() {
    super('invalid token');
    this.name = 'InvalidTokenError';
  }
}

/** Public sign-up is turned off on this installation. */
export class SignupDisabledError extends Error {
  constructor() {
    super('signup disabled');
    this.name = 'SignupDisabledError';
  }
}

/** The email belongs to a company that signs its people in with its own provider (spec 0022). */
export class SsoRequiredError extends Error {
  constructor() {
    super('sso required');
    this.name = 'SsoRequiredError';
  }
}

/**
 * The password was right and the login needs a second step (spec 0036): the code of the
 * authenticator app (`verify`), or setting the app up first because a company requires it
 * (`enroll`). Not a failure: the login page shows the second step.
 */
export class MfaRequiredError extends Error {
  readonly challenge: string;
  readonly mode: 'verify' | 'enroll';
  /** In mode verify, which second steps the person has (spec 0046). */
  readonly methods: { app: boolean; passkey: boolean };

  constructor(challenge: string, mode: 'verify' | 'enroll', methods = { app: true, passkey: false }) {
    super('second step required');
    this.name = 'MfaRequiredError';
    this.challenge = challenge;
    this.mode = mode;
    this.methods = methods;
  }
}

/** The session ended (expired, revoked or logged out elsewhere) in the middle of use. */
export { UnauthenticatedError } from '@/shared/http/api-error';

/** The session to close no longer exists. */
export class SessionNotFoundError extends Error {
  constructor() {
    super('session not found');
    this.name = 'SessionNotFoundError';
  }
}

export interface FieldError {
  /** Field name as the contract spells it, e.g. `password` or `current_password`. */
  field: string;
  /** Stable code, e.g. `password_too_common`. */
  code: string;
}

/** The backend rejected some fields. */
export class ValidationError extends Error {
  readonly fields: FieldError[];

  constructor(fields: FieldError[]) {
    super('validation failed');
    this.name = 'ValidationError';
    this.fields = fields;
  }
}
