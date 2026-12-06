// Composition root (ADR-0036): here, and only here, adapters are instantiated and wired to the
// use cases. No DI library. Each module adds its factory when it needs one. This file is the
// only place outside a module allowed to import the module's adapters and use cases.

import { HttpIdentityApiAdapter } from '@/modules/identity/adapters/http-identity-api-adapter';
import { createForgotPassword, type ForgotPassword } from '@/modules/identity/application/use-cases/forgot-password';
import { createGetCurrentUser, type GetCurrentUser } from '@/modules/identity/application/use-cases/get-current-user';
import { createLogin, type Login } from '@/modules/identity/application/use-cases/login';
import { createLogout, type Logout } from '@/modules/identity/application/use-cases/logout';
import {
  createResendVerification,
  type ResendVerification,
} from '@/modules/identity/application/use-cases/resend-verification';
import { createResetPassword, type ResetPassword } from '@/modules/identity/application/use-cases/reset-password';
import { createSignup, type Signup } from '@/modules/identity/application/use-cases/signup';
import { createVerifyEmail, type VerifyEmail } from '@/modules/identity/application/use-cases/verify-email';
import type { IdentityApiPort } from '@/modules/identity/ports/identity-api-port';

export interface Container {
  identity: {
    getCurrentUser: GetCurrentUser;
    login: Login;
    logout: Logout;
    signup: Signup;
    verifyEmail: VerifyEmail;
    resendVerification: ResendVerification;
    forgotPassword: ForgotPassword;
    resetPassword: ResetPassword;
  };
}

/** Ports the container needs. Tests pass fakes for some of them; the rest use the HTTP adapters. */
export interface ContainerPorts {
  identityApi: IdentityApiPort;
}

export function createContainer(overrides: Partial<ContainerPorts> = {}): Container {
  const ports: ContainerPorts = {
    identityApi: overrides.identityApi ?? new HttpIdentityApiAdapter(),
  };
  return {
    identity: {
      getCurrentUser: createGetCurrentUser(ports.identityApi),
      login: createLogin(ports.identityApi),
      logout: createLogout(ports.identityApi),
      signup: createSignup(ports.identityApi),
      verifyEmail: createVerifyEmail(ports.identityApi),
      resendVerification: createResendVerification(ports.identityApi),
      forgotPassword: createForgotPassword(ports.identityApi),
      resetPassword: createResetPassword(ports.identityApi),
    },
  };
}
