import { zodResolver } from '@hookform/resolvers/zod';
import { useForm } from 'react-hook-form';
import { z } from 'zod';

import type { EmailValues } from '../../components/email-form';
import type { ResetPasswordValues } from '../../components/reset-password-form';
import type { SignupValues } from '../../components/signup-form';
import { displayNameField, emailField, newPasswordField } from './schemas';

const signupSchema: z.ZodType<SignupValues, SignupValues> = z.object({
  email: emailField,
  displayName: displayNameField,
  password: newPasswordField,
});

const emailSchema: z.ZodType<EmailValues, EmailValues> = z.object({ email: emailField });

const resetSchema: z.ZodType<ResetPasswordValues, ResetPasswordValues> = z.object({ password: newPasswordField });

export function useSignupForm() {
  return useForm<SignupValues>({
    resolver: zodResolver(signupSchema),
    defaultValues: { email: '', displayName: '', password: '' },
  });
}

export function useEmailForm(email = '') {
  return useForm<EmailValues>({ resolver: zodResolver(emailSchema), defaultValues: { email } });
}

export function useResetPasswordForm() {
  return useForm<ResetPasswordValues>({ resolver: zodResolver(resetSchema), defaultValues: { password: '' } });
}
