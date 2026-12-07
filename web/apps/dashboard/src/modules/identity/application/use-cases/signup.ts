import type { IdentityApiPort, SignupInput } from '../../ports/identity-api-port';

export type Signup = (input: SignupInput) => Promise<void>;

/**
 * Creates an account and sends the confirmation email. The answer is the same whether the email
 * was new or not (no enumeration). Rejects with ValidationError, SignupDisabledError or RateLimitedError.
 */
export function createSignup(api: IdentityApiPort): Signup {
  return (input) => api.signup({ ...input, email: input.email.trim(), displayName: input.displayName.trim() });
}
