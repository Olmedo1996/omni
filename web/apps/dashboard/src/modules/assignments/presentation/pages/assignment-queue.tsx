import { FormError } from '@omni/ui/components/form-alert';
import { useTranslation } from 'react-i18next';

import { contactDisplayName, useContact } from '@/modules/contacts';
import { useCompanyMembers } from '@/modules/tenancy';
import { ApiError, UnauthenticatedError } from '@/shared/http/api-error';

import { QueueNotFoundError } from '../../domain/errors';
import { QueuePanel } from '../components/queue-panel';
import { useAssignmentQueue } from '../hooks/queue';

const timeZone = () => Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC';

function useErrorText(err: unknown): string {
  const { t } = useTranslation();
  if (err instanceof QueueNotFoundError) return t('assignment.errors.notFound');
  if (err instanceof UnauthenticatedError) return t('common.errors.sessionEnded');
  if (err instanceof ApiError) return t('common.errors.generic');
  return t('common.errors.offline');
}

/** A contact by name; the query is shared with the rest of the app. */
function ContactLabel({ id }: { id: string }) {
  const contact = useContact(id).data;
  return <>{contact ? contactDisplayName(contact) : ''}</>;
}

/** The queue screen of an inbox, for its admins and supervisors (spec 0027 §9). */
export function AssignmentQueueSection({ inboxId }: { inboxId: string }) {
  const { t } = useTranslation();
  const queue = useAssignmentQueue(inboxId);
  const people = useCompanyMembers();
  const errorText = useErrorText(queue.error);
  if (queue.isError) return <FormError message={errorText} />;
  if (!queue.data) return <p role="status">{t('common.loading')}</p>;
  const names = new Map((people.data ?? []).map((p) => [p.userId, p.displayName]));
  return (
    <QueuePanel
      queue={queue.data}
      personName={(id) => names.get(id) ?? ''}
      renderContact={(id) => <ContactLabel id={id} />}
      timeZone={timeZone()}
      refreshing={queue.isFetching}
      onRefresh={() => void queue.refetch()}
    />
  );
}
