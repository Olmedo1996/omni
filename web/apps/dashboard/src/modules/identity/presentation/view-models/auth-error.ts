// Turns the errors of the identity use cases into what the forms show. Fixed Spanish texts
// until spec 0006 adds i18n.

import {
  EmailNotVerifiedError,
  InvalidCredentialsError,
  InvalidTokenError,
  RateLimitedError,
  SignupDisabledError,
  UnauthenticatedError,
  ValidationError,
} from '../../domain/errors';

/** "2 minutos", "30 segundos": rounded up, so the user never retries too early. */
export function waitText(seconds: number): string {
  if (seconds < 60) return seconds === 1 ? '1 segundo' : `${seconds} segundos`;
  const minutes = Math.ceil(seconds / 60);
  return minutes === 1 ? '1 minuto' : `${minutes} minutos`;
}

/** A fetch that never reached the server (offline, DNS, CORS) rejects with a TypeError. */
export const isOffline = (err: unknown) => err instanceof TypeError;

/** Message for an error the form cannot attach to one field. */
export function formErrorMessage(err: unknown): string {
  if (err instanceof InvalidCredentialsError) return 'El email o la contraseña no son correctos.';
  if (err instanceof EmailNotVerifiedError) return 'Confirma tu email antes de iniciar sesión.';
  if (err instanceof RateLimitedError)
    return `Demasiados intentos. Vuelve a intentarlo en ${waitText(err.retryAfterSeconds)}.`;
  if (err instanceof InvalidTokenError) return 'El enlace no es válido, ya se usó o caducó.';
  if (err instanceof SignupDisabledError) return 'El registro está desactivado. Pide una invitación.';
  if (err instanceof UnauthenticatedError) return 'Tu sesión terminó. Vuelve a iniciar sesión.';
  if (err instanceof ValidationError) return 'Revisa los campos marcados.';
  if (isOffline(err)) return 'Sin conexión. Revisa tu red e inténtalo de nuevo.';
  return 'Algo salió mal. Inténtalo de nuevo en unos minutos.';
}

const FIELD_MESSAGES: Record<string, string> = {
  required: 'Este campo es obligatorio.',
  too_long: 'Es demasiado largo.',
  invalid_email: 'Escribe un email válido.',
  invalid_locale: 'Idioma no válido.',
  invalid_time_zone: 'Zona horaria no válida.',
  password_too_short: 'Mínimo 10 caracteres.',
  password_too_long: 'Máximo 128 caracteres.',
  password_too_common: 'Es una contraseña demasiado común. Elige otra.',
  password_equals_email: 'La contraseña no puede ser tu email.',
  invalid_password: 'La contraseña no es correcta.',
};

/** Message for a field error code of the backend. */
export function fieldErrorMessage(code: string): string {
  return FIELD_MESSAGES[code] ?? 'Valor no válido.';
}

/**
 * Field messages of a ValidationError, keyed by the form's field names. `fieldMap` maps contract
 * names (e.g. `display_name`) to form names; unmapped fields are ignored (the form error covers them).
 */
export function toFieldMessages<K extends string>(
  err: unknown,
  fieldMap: Record<string, K>,
): Partial<Record<K, string>> {
  const out: Partial<Record<K, string>> = {};
  if (!(err instanceof ValidationError)) return out;
  for (const f of err.fields) {
    const key = fieldMap[f.field];
    if (key && out[key] === undefined) out[key] = fieldErrorMessage(f.code);
  }
  return out;
}
