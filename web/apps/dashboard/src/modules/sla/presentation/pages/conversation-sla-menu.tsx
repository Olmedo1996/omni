import { Button } from '@omni/ui/components/button';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@omni/ui/components/dropdown-menu';
import { FormError } from '@omni/ui/components/form-alert';
import { CheckIcon, ChevronDownIcon, TimerIcon } from 'lucide-react';
import { useTranslation } from 'react-i18next';

import { loadLazyTexts } from '@/shared/i18n/lazy-texts';
import { useTranslateMessage } from '@/shared/i18n/message';

import { type RunningSla, TARGET_KINDS, targetOf } from '../../domain/sla';
import { useSetConversationSla } from '../hooks/mutations';
import { usePolicies } from '../hooks/queries';
import { useDateText } from '../view-models/dates';
import { errorMessage } from '../view-models/messages';

loadLazyTexts();

/**
 * The SLA menu of a conversation (spec 0034 §9): the three targets with their deadline and
 * status, and, for admins and supervisors, apply, change or remove the policy.
 */
export function ConversationSlaMenu({
  conversationId,
  sla,
  canApply,
  resolved,
}: {
  conversationId: string;
  sla: RunningSla | null;
  /** Admins and supervisors (sla.apply). */
  canApply: boolean;
  resolved: boolean;
}) {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const date = useDateText();
  const editable = canApply && !resolved;
  const policies = usePolicies(false, editable);
  const set = useSetConversationSla(conversationId);
  if (!sla && !editable) return null;
  const others = (policies.data ?? []).filter((p) => p.id !== sla?.policyId);

  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button type="button" size="sm" variant="outline" disabled={set.isPending}>
            <TimerIcon aria-hidden="true" />
            {sla ? sla.policyName : t('sla.menu.label')}
            <ChevronDownIcon aria-hidden="true" />
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" className="min-w-64">
          {sla ? (
            <DropdownMenuGroup aria-label={t('sla.menu.targets', { name: sla.policyName })}>
              <DropdownMenuLabel>{t('sla.menu.targets', { name: sla.policyName })}</DropdownMenuLabel>
              {TARGET_KINDS.map((k) => {
                const target = targetOf(sla, k);
                if (target.status === null) return null;
                return (
                  <div key={k} className="flex items-baseline justify-between gap-3 px-2 py-1 text-sm">
                    <span>{t(`sla.targets.${k}`)}</span>
                    <span className="text-right text-xs text-muted-foreground">
                      {t(`sla.status.${target.status}`)}
                      {target.dueAt && target.status === 'running' ? (
                        <span className="block">{t('sla.menu.due', { when: date(target.dueAt) })}</span>
                      ) : null}
                    </span>
                  </div>
                );
              })}
            </DropdownMenuGroup>
          ) : (
            <DropdownMenuLabel>{t('sla.menu.none')}</DropdownMenuLabel>
          )}
          {editable ? (
            <>
              <DropdownMenuSeparator />
              <DropdownMenuGroup aria-label={sla ? t('sla.menu.change') : t('sla.menu.apply')}>
                <DropdownMenuLabel>{sla ? t('sla.menu.change') : t('sla.menu.apply')}</DropdownMenuLabel>
                {others.length === 0 ? (
                  <p className="px-2 py-1 text-xs text-muted-foreground">{t('sla.menu.noPolicies')}</p>
                ) : (
                  others.map((p) => (
                    <DropdownMenuItem key={p.id} onSelect={() => set.mutate(p.id)}>
                      <CheckIcon aria-hidden="true" className="invisible" />
                      {p.name}
                    </DropdownMenuItem>
                  ))
                )}
              </DropdownMenuGroup>
              {sla ? (
                <>
                  <DropdownMenuSeparator />
                  <DropdownMenuItem variant="destructive" onSelect={() => set.mutate(null)}>
                    {t('sla.menu.remove')}
                  </DropdownMenuItem>
                </>
              ) : null}
            </>
          ) : null}
        </DropdownMenuContent>
      </DropdownMenu>
      {set.error ? <FormError message={translate(errorMessage(set.error))} /> : null}
    </>
  );
}
