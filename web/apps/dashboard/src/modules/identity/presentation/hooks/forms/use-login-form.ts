import { zodResolver } from '@hookform/resolvers/zod';
import { useForm } from 'react-hook-form';
import { z } from 'zod';

import { msg } from '@/shared/i18n/message';

import type { LoginValues } from '../../components/login-form';
import { emailField } from './schemas';

// Client rules are a help; the backend decides (spec 0003 §9).
export const loginSchema: z.ZodType<LoginValues, LoginValues> = z.object({
  email: emailField,
  password: z.string().min(1, msg('identity.validation.passwordRequired')),
});

export function useLoginForm(email = '') {
  return useForm<LoginValues>({ resolver: zodResolver(loginSchema), defaultValues: { email, password: '' } });
}
