import { Button } from '@omni/ui/components/button';
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@omni/ui/components/dialog';
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from '@omni/ui/components/empty';
import { PageContainer, PageHeader } from '@omni/ui/components/page-header';
import { Skeleton } from '@omni/ui/components/skeleton';
import { Table, TableBody, TableCaption, TableCell, TableHead, TableHeader, TableRow } from '@omni/ui/components/table';
import { Link, useNavigate } from '@tanstack/react-router';
import { PlusIcon } from 'lucide-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import { useActiveTenant } from '@/modules/tenancy';
import { loadLazyTexts } from '@/shared/i18n/lazy-texts';
import { useDocumentTitle } from '@/shared/i18n/use-document-title';

import { TeamForm } from '../components/team-form';
import { useCreateTeam } from '../hooks/mutations';
import { useTeams } from '../hooks/queries';
import { errorMessage, fieldErrors } from '../view-models/messages';

loadLazyTexts();

/** /settings/teams (spec 0019 §8): the teams of the company; admins create and open each one. */
export function TeamsPage() {
  const { t } = useTranslation();
  useDocumentTitle('teams.list.title');
  const isAdmin = useActiveTenant().data?.role === 'admin';
  const teams = useTeams();

  return (
    <PageContainer>
      <PageHeader title={t('teams.list.title')} description={t('teams.list.description')} />
      {isAdmin ? <CreateTeamDialog /> : null}
      {teams.isPending ? (
        <div className="flex flex-col gap-2" aria-busy="true">
          {[0, 1, 2].map((i) => (
            <Skeleton key={i} className="h-10 w-full" />
          ))}
        </div>
      ) : teams.isError ? (
        <div role="alert" className="flex flex-col items-start gap-2 text-sm">
          {t('teams.list.loadError')}
          <Button type="button" size="sm" variant="outline" onClick={() => void teams.refetch()}>
            {t('common.retry')}
          </Button>
        </div>
      ) : teams.data.length === 0 ? (
        <Empty>
          <EmptyHeader>
            <EmptyTitle>{t('teams.list.empty')}</EmptyTitle>
            <EmptyDescription>{isAdmin ? t('teams.list.emptyAdmin') : t('teams.list.emptyMember')}</EmptyDescription>
          </EmptyHeader>
        </Empty>
      ) : (
        <Table>
          <TableCaption className="sr-only">{t('teams.list.title')}</TableCaption>
          <TableHeader>
            <TableRow>
              <TableHead scope="col">{t('teams.list.name')}</TableHead>
              <TableHead scope="col">{t('teams.list.descriptionColumn')}</TableHead>
              <TableHead scope="col" className="text-right">
                {t('teams.list.members')}
              </TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {teams.data.map((team) => (
              <TableRow key={team.id}>
                <TableCell>
                  <Link
                    to="/settings/teams/$teamId"
                    params={{ teamId: team.id }}
                    className="font-medium underline-offset-4 hover:underline"
                    aria-label={t('teams.list.open', { name: team.name })}
                  >
                    {team.name}
                  </Link>
                </TableCell>
                <TableCell className="max-w-80 truncate text-muted-foreground">{team.description}</TableCell>
                <TableCell className="text-right tabular-nums">{team.memberCount}</TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}
    </PageContainer>
  );
}

/** "New team": a dialog with the form; on success it opens the team to add its members. */
function CreateTeamDialog() {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const [open, setOpen] = useState(false);
  const create = useCreateTeam();
  return (
    <>
      <div>
        <Button type="button" onClick={() => setOpen(true)}>
          <PlusIcon aria-hidden="true" />
          {t('teams.list.new')}
        </Button>
      </div>
      <Dialog
        open={open}
        onOpenChange={(o) => {
          if (!o) create.reset();
          setOpen(o);
        }}
      >
        <DialogContent closeLabel={t('teams.common.close')}>
          <DialogTitle>{t('teams.create.title')}</DialogTitle>
          <DialogDescription>{t('teams.create.description')}</DialogDescription>
          <TeamForm
            id="team-create"
            busy={create.isPending}
            error={create.error ? errorMessage(create.error) : undefined}
            fieldErrors={fieldErrors(create.error)}
            submitLabel={t('teams.create.submit')}
            busyLabel={t('teams.create.submitting')}
            onSubmit={(fields) =>
              create.mutate(fields, {
                onSuccess: (team) => {
                  setOpen(false);
                  void navigate({ to: '/settings/teams/$teamId', params: { teamId: team.id } });
                },
              })
            }
          />
        </DialogContent>
      </Dialog>
    </>
  );
}
