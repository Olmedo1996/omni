// Errors the tenancy use cases can return. The adapter translates the problem `code` into these;
// presentation turns them into messages (spec 0004 §7).

class TenancyError extends Error {
  constructor(name: string, message: string) {
    super(message);
    this.name = name;
  }
}

/** The session has no active company (or lost it): choose again. */
export class NoActiveTenantError extends TenancyError {
  constructor() {
    super('NoActiveTenantError', 'no active tenant');
  }
}
/** Another tab switched the session's company: reload the active one (409 active_tenant_changed). */
export class ActiveTenantChangedError extends TenancyError {
  constructor() {
    super('ActiveTenantChangedError', 'active tenant changed');
  }
}
/** The role does not allow the action. */
export class ForbiddenError extends TenancyError {
  constructor() {
    super('ForbiddenError', 'forbidden');
  }
}
/** The company, member or invitation does not exist (or is not visible). */
export class NotFoundError extends TenancyError {
  constructor() {
    super('NotFoundError', 'not found');
  }
}
/** The change would leave the company without admins. */
export class LastAdminError extends TenancyError {
  constructor() {
    super('LastAdminError', 'last admin');
  }
}
/** Someone saved the settings in between: reload. */
export class VersionConflictError extends TenancyError {
  constructor() {
    super('VersionConflictError', 'version conflict');
  }
}
export class AlreadyMemberError extends TenancyError {
  constructor() {
    super('AlreadyMemberError', 'already a member');
  }
}
export class InvitationPendingError extends TenancyError {
  constructor() {
    super('InvitationPendingError', 'invitation pending');
  }
}
export class InvitationNotPendingError extends TenancyError {
  constructor() {
    super('InvitationNotPendingError', 'invitation not pending');
  }
}
/** The invitation link is invalid, used, revoked or expired. */
export class InvalidInvitationError extends TenancyError {
  constructor() {
    super('InvalidInvitationError', 'invalid invitation token');
  }
}
/** The invitation is for another email than the session's. */
export class EmailMismatchError extends TenancyError {
  constructor() {
    super('EmailMismatchError', 'invitation email mismatch');
  }
}
/** A confirmed account exists for that email: log in instead. */
export class AccountExistsError extends TenancyError {
  constructor() {
    super('AccountExistsError', 'account exists');
  }
}
export class TenantCreationDisabledError extends TenancyError {
  constructor() {
    super('TenantCreationDisabledError', 'tenant creation disabled');
  }
}
export class EmailNotVerifiedError extends TenancyError {
  constructor() {
    super('EmailNotVerifiedError', 'email not verified');
  }
}
export class InvalidSetupCodeError extends TenancyError {
  constructor() {
    super('InvalidSetupCodeError', 'invalid setup code');
  }
}
export class SetupDoneError extends TenancyError {
  constructor() {
    super('SetupDoneError', 'setup done');
  }
}

export class RateLimitedError extends TenancyError {
  readonly retryAfterSeconds: number;

  constructor(retryAfterSeconds: number) {
    super('RateLimitedError', `rate limited for ${retryAfterSeconds}s`);
    this.retryAfterSeconds = retryAfterSeconds;
  }
}

export interface FieldError {
  field: string;
  code: string;
}

export class ValidationError extends TenancyError {
  readonly fields: FieldError[];

  constructor(fields: FieldError[]) {
    super('ValidationError', 'validation failed');
    this.fields = fields;
  }
}

/** The member belongs to other companies, so an admin of one cannot reset their two-step sign-in (spec 0036). */
export class MfaOtherCompaniesError extends TenancyError {
  constructor() {
    super('MfaOtherCompaniesError', 'member belongs to other companies');
  }
}
/** Another custom role of the company has that name (spec 0056). */
export class RoleNameTakenError extends TenancyError {
  constructor() {
    super('RoleNameTakenError', 'role name taken');
  }
}
/** The company already has the most custom roles it may have (spec 0056). */
export class RoleLimitError extends TenancyError {
  constructor() {
    super('RoleLimitError', 'role limit');
  }
}
