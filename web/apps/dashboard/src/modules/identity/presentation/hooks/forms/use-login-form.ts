import { zodResolver } from '@hookform/resolvers/zod';
import { useForm } from 'react-hook-form';
import { z } from 'zod';

import type { LoginValues } from '../../components/login-form';
import { emailField } from './schemas';

// Client rules are a help; the backend decides (spec 0003 §9).
export const loginSchema: z.ZodType<LoginValues, LoginValues> = z.object({
  email: emailField,
  password: z.string().min(1, 'Escribe tu contraseña.'),
});

export function useLoginForm(email = '') {
  return useForm<LoginValues>({ resolver: zodResolver(loginSchema), defaultValues: { email, password: '' } });
}
