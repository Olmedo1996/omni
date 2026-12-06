import { z } from 'zod';

import { PASSWORD_MAX_LENGTH, PASSWORD_MIN_LENGTH, passwordLength } from '../../../domain/password-policy';

// Client rules are a help; the backend decides (spec 0003 §9). Fixed Spanish until spec 0006.

export const emailField = z.string().trim().min(1, 'Escribe tu email.').pipe(z.email('Escribe un email válido.'));

export const newPasswordField = z
  .string()
  .refine((p) => passwordLength(p) >= PASSWORD_MIN_LENGTH, `Mínimo ${PASSWORD_MIN_LENGTH} caracteres.`)
  .refine((p) => passwordLength(p) <= PASSWORD_MAX_LENGTH, `Máximo ${PASSWORD_MAX_LENGTH} caracteres.`);

export const displayNameField = z.string().trim().min(1, 'Escribe tu nombre.').max(100, 'Máximo 100 caracteres.');

export const PASSWORD_HINT = `Mínimo ${PASSWORD_MIN_LENGTH} caracteres. Evita contraseñas comunes.`;
