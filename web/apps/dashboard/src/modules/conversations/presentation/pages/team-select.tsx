import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@omni/ui/components/alert-dialog';
import { SelectField } from '@omni/ui/components/select-field';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import { useEnsureTeamMembers, useTeams } from '@/modules/teams';
import { useCompanyMembers } from '@/modules/tenancy';

import type { Conversation } from '../../domain/conversation';

const NONE = 'none';

/**
 * The team of the conversation (spec 0019 §8). Handing it to a team the owner is not in sends it
 * back to that team's queue, so the select says so first and waits for a yes.
 */
export function TeamSelect({
  c,
  busy,
  onChange,
}: {
  c: Conversation;
  busy: boolean;
  onChange: (teamId: string | null) => void;
}) {
  const { t } = useTranslation();
  const teams = useTeams().data ?? [];
  const people = useCompanyMembers().data ?? [];
  const ensureMembers = useEnsureTeamMembers();
  const [checking, setChecking] = useState(false);
  const [pending, setPending] = useState<string | null>(null);

  const choose = async (value: string) => {
    const teamId = value === NONE ? null : value;
    if (teamId === c.teamId) return;
    // Without an owner, or taking the team away, nobody is released.
    if (teamId === null || c.assigneeId === null) {
      onChange(teamId);
      return;
    }
    setChecking(true);
    try {
      const members = await ensureMembers(teamId);
      if (members.some((m) => m.userId === c.assigneeId)) onChange(teamId);
      else setPending(teamId);
    } catch {
      // The server decides anyway; without the list, ask before handing it over.
      setPending(teamId);
    } finally {
      setChecking(false);
    }
  };

  const owner = people.find((p) => p.userId === c.assigneeId)?.displayName || t('conversations.team.theOwner');
  const pendingName = teams.find((team) => team.id === pending)?.name ?? '';
  // A team deleted meanwhile still shows as chosen until the conversation is read again.
  const options = [
    { value: NONE, label: t('conversations.team.none') },
    ...teams.map((team) => ({ value: team.id, label: team.name })),
  ];
  return (
    <>
      <SelectField
        id={`team-${c.id}`}
        label={t('conversations.panel.team')}
        value={c.teamId ?? NONE}
        disabled={busy || checking}
        onValueChange={(v) => void choose(v)}
        options={options}
      />
      <AlertDialog open={pending !== null} onOpenChange={(open) => (open ? undefined : setPending(null))}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>{t('conversations.team.releaseTitle', { team: pendingName })}</AlertDialogTitle>
            <AlertDialogDescription>
              {t('conversations.team.releaseDescription', { owner, team: pendingName })}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>{t('conversations.team.cancel')}</AlertDialogCancel>
            <AlertDialogAction
              onClick={() => {
                if (pending) onChange(pending);
                setPending(null);
              }}
            >
              {t('conversations.team.confirm')}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </>
  );
}
