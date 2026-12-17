import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';

import { useContainer } from '@/shared/di/container-context';

import { AVAILABILITY, type Availability } from '../../domain/assignment';

export const ASSIGNMENTS_KEY = ['assignments'] as const;
export const AVAILABILITY_KEY = [...ASSIGNMENTS_KEY, 'availability'] as const;

/** The availability of the signed-in person in the active company (spec 0027 §9). */
export function useMyAvailability(enabled = true) {
  const c = useContainer();
  return useQuery({
    queryKey: AVAILABILITY_KEY,
    queryFn: () => c.assignments.getMyAvailability(),
    enabled,
    staleTime: 60_000,
    retry: false,
  });
}

/** Changes it at once on screen; a failure puts the previous one back. */
export function useSetAvailability() {
  const c = useContainer();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (status: Availability) => c.assignments.setMyAvailability(status),
    onMutate: async (status) => {
      await qc.cancelQueries({ queryKey: AVAILABILITY_KEY });
      const previous = qc.getQueryData<Availability>(AVAILABILITY_KEY);
      qc.setQueryData(AVAILABILITY_KEY, status);
      return { previous };
    },
    onError: (_err, _status, ctx) => {
      if (ctx?.previous) qc.setQueryData(AVAILABILITY_KEY, ctx.previous);
    },
    onSuccess: (saved) => qc.setQueryData(AVAILABILITY_KEY, saved),
  });
}

/** One choice of the user menu, in the shape its other preferences use. */
export interface AvailabilityChoice {
  label: string;
  value: Availability;
  options: { value: Availability; label: string }[];
  onChange: (value: Availability) => void;
  disabled: boolean;
  /** The colour of the dot next to the name: green, amber or grey. */
  tone: 'online' | 'busy' | 'offline';
  /** What could not be done, for the menu to show. */
  error?: string;
}

/** The availability selector of the user menu; undefined until it is known. */
export function useAvailabilityChoice(): AvailabilityChoice | undefined {
  const { t } = useTranslation();
  const current = useMyAvailability();
  const set = useSetAvailability();
  if (!current.data) return undefined;
  return {
    label: t('common.availability.label'),
    value: current.data,
    options: AVAILABILITY.map((value) => ({ value, label: t(`common.availability.statuses.${value}`) })),
    onChange: (value) => {
      if (value !== current.data) set.mutate(value);
    },
    disabled: set.isPending,
    tone: current.data,
    error: set.isError ? t('common.availability.notSaved') : undefined,
  };
}

/** «Cambiar disponibilidad: …» for the palette: one command per status that is not the current one. */
export function useAvailabilityCommands(): { id: string; label: string; run: () => void }[] {
  const { t } = useTranslation();
  const current = useMyAvailability().data;
  const set = useSetAvailability();
  if (!current) return [];
  return AVAILABILITY.filter((s) => s !== current).map((s) => ({
    id: `availability-${s}`,
    label: t('common.availability.palette', { status: t(`common.availability.statuses.${s}`) }),
    run: () => set.mutate(s),
  }));
}
