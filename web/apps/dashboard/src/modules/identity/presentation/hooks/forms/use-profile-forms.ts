import { zodResolver } from '@hookform/resolvers/zod';
import { useForm } from 'react-hook-form';
import { z } from 'zod';

import { msg } from '@/shared/i18n/message';

import type { User } from '../../../domain/user';
import type { ChangePasswordValues } from '../../components/change-password-form';
import type { ProfileValues } from '../../components/profile-form';
import { displayNameField, newPasswordField } from './schemas';

const profileSchema: z.ZodType<ProfileValues, ProfileValues> = z.object({
  displayName: displayNameField,
  locale: z.enum(['es', 'en']),
  timeZone: z.string().min(1, msg('identity.validation.timeZoneRequired')),
});

const changePasswordSchema: z.ZodType<ChangePasswordValues, ChangePasswordValues> = z.object({
  current: z.string().min(1, msg('identity.validation.currentPasswordRequired')),
  next: newPasswordField,
});

export function useProfileForm(user: User) {
  return useForm<ProfileValues>({
    resolver: zodResolver(profileSchema),
    defaultValues: { displayName: user.displayName, locale: user.locale, timeZone: user.timeZone },
  });
}

export function useChangePasswordForm() {
  return useForm<ChangePasswordValues>({
    resolver: zodResolver(changePasswordSchema),
    defaultValues: { current: '', next: '' },
  });
}
