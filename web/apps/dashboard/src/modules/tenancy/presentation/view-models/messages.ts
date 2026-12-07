import { ApiError, UnauthenticatedError } from '@/shared/http/api-error';

import {
  AccountExistsError,
  ActiveTenantChangedError,
  AlreadyMemberError,
  EmailMismatchError,
  EmailNotVerifiedError,
  type FieldError,
  ForbiddenError,
  InvalidInvitationError,
  InvalidSetupCodeError,
  InvitationNotPendingError,
  InvitationPendingError,
  LastAdminError,
  NoActiveTenantError,
  NotFoundError,
  RateLimitedError,
  SetupDoneError,
  TenantCreationDisabledError,
  ValidationError,
  VersionConflictError,
} from '../../domain/errors';
import type { Role } from '../../domain/role';

export const ROLE_LABELS: Record<Role, string> = {
  admin: 'Administrador/a',
  supervisor: 'Supervisor/a',
  agent: 'Agente',
};

/** Message for an error not tied to a field (Spanish until spec 0006). */
export function errorMessage(err: unknown): string {
  if (err instanceof LastAdminError)
    return 'La empresa necesita al menos un administrador. Nombra a otra persona administradora antes.';
  if (err instanceof VersionConflictError)
    return 'Alguien cambió esto mientras editabas. Recarga para ver los datos nuevos.';
  if (err instanceof AlreadyMemberError) return 'Esa persona ya es miembro de la empresa.';
  if (err instanceof InvitationPendingError) return 'Ya hay una invitación pendiente para ese email.';
  if (err instanceof InvitationNotPendingError) return 'La invitación ya no está pendiente.';
  if (err instanceof InvalidInvitationError)
    return 'El enlace de invitación no es válido o ya se usó. Pide una invitación nueva.';
  if (err instanceof EmailMismatchError) return 'Esta invitación es para otro email.';
  if (err instanceof AccountExistsError) return 'Ya existe una cuenta con ese email. Inicia sesión para aceptar.';
  if (err instanceof TenantCreationDisabledError) return 'En esta instalación no se pueden crear empresas.';
  if (err instanceof EmailNotVerifiedError) return 'Confirma tu email antes de crear una empresa.';
  if (err instanceof InvalidSetupCodeError) return 'El código de instalación no es correcto.';
  if (err instanceof SetupDoneError) return 'Esta instalación ya está configurada.';
  if (err instanceof ForbiddenError) return 'Tu rol no permite hacer esto.';
  if (err instanceof NotFoundError) return 'No existe o ya no tienes acceso.';
  if (err instanceof NoActiveTenantError) return 'Ya no tienes acceso a esta empresa.';
  if (err instanceof ActiveTenantChangedError)
    return 'Cambiaste de empresa en otra pestaña. No se guardó nada: te mostramos la empresa activa.';
  if (err instanceof UnauthenticatedError) return 'Tu sesión terminó. Vuelve a iniciar sesión.';
  if (err instanceof RateLimitedError)
    return `Demasiados intentos. Prueba de nuevo en ${Math.ceil(err.retryAfterSeconds / 60)} min.`;
  if (err instanceof ValidationError) return 'Revisa los campos marcados.';
  if (err instanceof ApiError) return 'No se pudo completar. Prueba de nuevo en un momento.';
  return 'Sin conexión con el servidor.';
}

const FIELD_MESSAGES: Record<string, string> = {
  required: 'Obligatorio.',
  too_long: 'Demasiado largo.',
  invalid_email: 'Email no válido.',
  invalid_locale: 'Idioma no válido.',
  invalid_time_zone: 'Zona horaria no válida.',
  password_too_short: 'Al menos 10 caracteres.',
  password_too_long: 'Como mucho 128 caracteres.',
  password_too_common: 'Esa contraseña es demasiado común.',
  password_equals_email: 'La contraseña no puede ser tu email.',
  invalid_role: 'Rol no válido.',
};

/** Field → message of a ValidationError (empty for other errors). */
export function fieldErrors(err: unknown): Record<string, string> {
  if (!(err instanceof ValidationError)) return {};
  return Object.fromEntries(err.fields.map((f: FieldError) => [f.field, FIELD_MESSAGES[f.code] ?? 'Valor no válido.']));
}
