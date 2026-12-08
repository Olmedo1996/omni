import type { Translation } from '../../translation';
import type { identity as es } from '../es/identity';

export const identity = {
  errors: {
    invalidCredentials: 'The email or the password is not correct.',
    emailNotVerified: 'Confirm your email before logging in.',
    invalidToken: 'The link is not valid, was already used or expired.',
    signupDisabled: 'Sign-up is turned off. Ask for an invitation.',
  },
  validation: {
    emailRequired: 'Enter your email.',
    passwordRequired: 'Enter your password.',
    currentPasswordRequired: 'Enter your current password.',
    nameRequired: 'Enter your name.',
    nameTooLong: 'At most {{nameMax}} characters.',
    timeZoneRequired: 'Choose a time zone.',
  },
  fields: {
    email: 'Email',
    name: 'Name',
    password: 'Password',
    newPassword: 'New password',
    passwordHint: 'At least {{passwordMin}} characters. Avoid common passwords.',
  },
  login: {
    title: 'Log in',
    submit: 'Log in',
    submitting: 'Logging in…',
    createAccount: 'Create an account',
    forgot: 'I forgot my password',
    resend: 'Send the confirmation email again',
    resent: 'If the account needs confirming, a new email is on its way.',
  },
  signup: {
    title: 'Create an account',
    submit: 'Create account',
    submitting: 'Creating…',
    sentTitle: 'Check your email',
    sentBody:
      'We sent an email to {{email}} with a link to continue. If it does not arrive in a few minutes, check your spam folder.',
    haveAccount: 'Already have an account?',
    login: 'Log in',
  },
  verify: {
    title: 'Confirm email',
    confirming: 'Confirming…',
    doneTitle: 'Email confirmed',
    doneBody: 'You can now log in.',
    invalidTitle: 'Invalid link',
    resendHelp: 'Enter your email and we will send you a new link.',
    resendSubmit: 'Send a new link',
  },
  forgot: {
    title: 'Recover password',
    submit: 'Send link',
    done: 'If there is an account with that email, an email with a link is on its way. It expires in 1 hour.',
    back: 'Back to log in',
  },
  reset: {
    title: 'New password',
    submit: 'Save password',
    submitting: 'Saving…',
    doneTitle: 'Password changed',
    doneBody: 'We closed all your sessions. Log in with your new password.',
    newLink: 'Ask for a new link',
  },
} satisfies Translation<typeof es>;
