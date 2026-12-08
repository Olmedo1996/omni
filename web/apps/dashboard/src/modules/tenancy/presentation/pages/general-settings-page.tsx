import { useTranslateMessage } from '@/shared/i18n/message';

import { VersionConflictError } from '../../domain/errors';
import { can } from '../../domain/role';
import { GeneralSettingsForm } from '../components/general-settings-form';
import { useUpdateTenant } from '../hooks/mutations';
import { useTenantSettings } from '../hooks/queries';
import { errorMessage, fieldErrors } from '../view-models/messages';

function timeZones(): string[] {
  try {
    return Intl.supportedValuesOf('timeZone');
  } catch {
    return ['UTC'];
  }
}

/** /settings/general (spec 0004 §9): name, language and time zone of the company. */
export function GeneralSettingsPage() {
  const translate = useTranslateMessage();
  const query = useTenantSettings();
  const update = useUpdateTenant();
  return (
    <section>
      <h1>Ajustes generales</h1>
      {query.data ? (
        <GeneralSettingsForm
          settings={query.data}
          canEdit={can(query.data.myRole, 'tenant.update')}
          timeZones={timeZones()}
          pending={update.isPending}
          saved={update.isSuccess}
          error={update.error ? errorMessage(update.error) : undefined}
          conflict={update.error instanceof VersionConflictError}
          fieldErrors={fieldErrors(update.error)}
          onSubmit={(changes) => {
            if (query.data) update.mutate({ changes, version: query.data.version });
          }}
          onReload={() => {
            update.reset();
            void query.refetch();
          }}
        />
      ) : query.isError ? (
        <p role="alert">{translate(errorMessage(query.error))}</p>
      ) : (
        <p>Cargando…</p>
      )}
    </section>
  );
}
