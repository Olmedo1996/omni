import { Button } from '@omni/ui/components/button';
import { ConfirmDialog } from '@omni/ui/components/confirm-dialog';
import { FormError } from '@omni/ui/components/form-alert';
import { PageContainer, PageHeader } from '@omni/ui/components/page-header';
import { SectionCard } from '@omni/ui/components/section-card';
import { Link, useNavigate, useParams } from '@tanstack/react-router';
import { Trash2Icon } from 'lucide-react';
import { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { useActiveTenant, useCompanyMembers } from '@/modules/tenancy';
import { loadLazyTexts } from '@/shared/i18n/lazy-texts';
import { useTranslateMessage } from '@/shared/i18n/message';
import { useDocumentTitle } from '@/shared/i18n/use-document-title';

import type { Team } from '../../domain/team';
import { MembersPanel } from '../components/members-panel';
import { TeamForm } from '../components/team-form';
import { useAddTeamMembers, useDeleteTeam, useRemoveTeamMember, useUpdateTeam } from '../hooks/mutations';
import { useTeam, useTeamMembers } from '../hooks/queries';
import { errorMessage, fieldErrors } from '../view-models/messages';

loadLazyTexts();

/** /settings/teams/$teamId (spec 0019 §8): name and description, members, delete. */
export function TeamDetailPage() {
  const { teamId } = useParams({ strict: false }) as { teamId: string };
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  useDocumentTitle('teams.list.title');
  const team = useTeam(teamId);
  const isAdmin = useActiveTenant().data?.role === 'admin';

  if (team.isError) {
    return (
      <PageContainer>
        <FormError message={translate(errorMessage(team.error))} />
        <Button asChild variant="outline">
          <Link to="/settings/teams">{t('teams.detail.back')}</Link>
        </Button>
      </PageContainer>
    );
  }
  if (!team.data) {
    return (
      <PageContainer>
        <p role="status">{t('common.loading')}</p>
      </PageContainer>
    );
  }
  return (
    <PageContainer>
      <PageHeader title={team.data.name} description={team.data.description || undefined} />
      <Link to="/settings/teams" className="text-sm underline-offset-4 hover:underline">
        {t('teams.detail.back')}
      </Link>
      <SectionCard title={t('teams.detail.general')}>
        <GeneralSection team={team.data} canManage={isAdmin} />
      </SectionCard>
      <SectionCard title={t('teams.members.title')}>
        <MembersSection id={teamId} canManage={isAdmin} />
      </SectionCard>
      {isAdmin ? <DeleteSection team={team.data} /> : null}
    </PageContainer>
  );
}

function GeneralSection({ team, canManage }: { team: Team; canManage: boolean }) {
  const { t } = useTranslation();
  const update = useUpdateTeam(team.id);
  const [saved, setSaved] = useState(false);
  return (
    <div className="flex flex-col gap-2">
      <TeamForm
        // A new version of the team resets the fields to what was saved.
        key={`${team.name}\u0000${team.description}\u0000${team.autoAssign}`}
        id="team-edit"
        initial={{ name: team.name, description: team.description, autoAssign: team.autoAssign }}
        busy={update.isPending}
        disabled={!canManage}
        error={update.error ? errorMessage(update.error) : undefined}
        fieldErrors={fieldErrors(update.error)}
        submitLabel={t('teams.detail.save')}
        busyLabel={t('teams.detail.saving')}
        onSubmit={(fields) => {
          setSaved(false);
          update.mutate(
            {
              ...(fields.name.trim() === team.name ? {} : { name: fields.name }),
              ...(fields.description.trim() === team.description ? {} : { description: fields.description }),
              ...(fields.autoAssign === undefined || fields.autoAssign === team.autoAssign
                ? {}
                : { autoAssign: fields.autoAssign }),
            },
            { onSuccess: () => setSaved(true) },
          );
        }}
      />
      {saved ? (
        <p role="status" className="text-sm text-muted-foreground">
          {t('teams.detail.saved')}
        </p>
      ) : null}
      {canManage ? null : <p className="text-sm text-muted-foreground">{t('teams.detail.readOnly')}</p>}
    </div>
  );
}

function MembersSection({ id, canManage }: { id: string; canManage: boolean }) {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const members = useTeamMembers(id);
  const company = useCompanyMembers();
  const add = useAddTeamMembers(id);
  const remove = useRemoveTeamMember(id);
  const candidates = useMemo(() => {
    const inTeam = new Set((members.data ?? []).map((m) => m.userId));
    return (company.data ?? [])
      .filter((m) => !inTeam.has(m.userId))
      .map((m) => ({ userId: m.userId, displayName: m.displayName }))
      .sort((a, b) => a.displayName.localeCompare(b.displayName));
  }, [members.data, company.data]);
  if (members.isError) return <FormError message={translate(errorMessage(members.error))} />;
  if (!members.data) return <p role="status">{t('common.loading')}</p>;
  const error = add.error ?? remove.error;
  return (
    <MembersPanel
      members={members.data}
      candidates={candidates}
      canManage={canManage}
      busy={add.isPending || remove.isPending}
      error={error ? errorMessage(error) : undefined}
      onAdd={(userId) => add.mutate([userId])}
      onRemove={(userId) => remove.mutate(userId)}
    />
  );
}

function DeleteSection({ team }: { team: Team }) {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const navigate = useNavigate();
  const del = useDeleteTeam(team.id);
  return (
    <div className="flex flex-col gap-2">
      <ConfirmDialog
        trigger={
          <Button type="button" variant="destructive" disabled={del.isPending} className="self-start">
            <Trash2Icon aria-hidden="true" />
            {t('teams.delete.button')}
          </Button>
        }
        title={t('teams.delete.confirm', { name: team.name })}
        description={t('teams.delete.description')}
        confirmLabel={t('teams.delete.yes')}
        cancelLabel={t('teams.common.cancel')}
        onConfirm={() => del.mutate(undefined, { onSuccess: () => void navigate({ to: '/settings/teams' }) })}
      />
      <FormError message={translate(del.error ? errorMessage(del.error) : undefined)} />
    </div>
  );
}
