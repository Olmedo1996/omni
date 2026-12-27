import { Button } from '@omni/ui/components/button';
import { CircleAlertIcon, Trash2Icon, TriangleAlertIcon, XIcon } from 'lucide-react';
import { useTranslation } from 'react-i18next';

import { LIMITS } from '../../domain/flow';
import { TextAreaField } from './fields';

export interface ProblemView {
  key: string;
  text: string;
  /** The block to go to; none for a problem of the whole flow. */
  nodeId?: string;
  nodeName?: string;
}

/** With nothing chosen: the description of the flow and what keeps it from being published. */
export function FlowPanel({
  description,
  problems,
  warnings,
  disabled,
  onDescription,
  onGoTo,
}: {
  description: string;
  problems: ProblemView[];
  warnings: ProblemView[];
  disabled: boolean;
  onDescription: (v: string) => void;
  onGoTo: (nodeId: string) => void;
}) {
  const { t } = useTranslation();
  const list = (items: ProblemView[], warn: boolean) => (
    <ul className="flex flex-col gap-1">
      {items.map((p) => (
        <li key={p.key} className="flex items-start gap-2 text-xs">
          {warn ? (
            <TriangleAlertIcon aria-hidden="true" className="mt-0.5 size-3.5 shrink-0 text-muted-foreground" />
          ) : (
            <CircleAlertIcon aria-hidden="true" className="mt-0.5 size-3.5 shrink-0 text-destructive" />
          )}
          <span className="min-w-0 flex-1">
            {p.nodeName ? <span className="font-medium">{p.nodeName}: </span> : null}
            {p.text}
          </span>
          {p.nodeId ? (
            <Button
              type="button"
              variant="link"
              size="sm"
              className="h-auto p-0 text-xs"
              onClick={() => (p.nodeId ? onGoTo(p.nodeId) : undefined)}
            >
              {t('flows.panel.goTo')}
            </Button>
          ) : null}
        </li>
      ))}
    </ul>
  );
  return (
    <div className="flex flex-col gap-4" data-testid="flow-panel">
      <div>
        <h2 className="text-sm font-semibold">{t('flows.panel.flowTitle')}</h2>
        <p className="text-xs text-muted-foreground">{t('flows.panel.flowHint')}</p>
      </div>
      <fieldset disabled={disabled}>
        <TextAreaField
          id="flow-description"
          label={t('flows.panel.description')}
          hint={t('flows.panel.descriptionHint')}
          value={description}
          maxLength={LIMITS.description}
          onChange={onDescription}
        />
      </fieldset>
      <section className="flex flex-col gap-2" aria-labelledby="flow-problems">
        <h3 id="flow-problems" className="text-sm font-medium">
          {t('flows.panel.problems')}
        </h3>
        {problems.length === 0 ? (
          <p className="text-xs text-muted-foreground">{t('flows.panel.noProblems')}</p>
        ) : (
          list(problems, false)
        )}
      </section>
      {warnings.length > 0 ? (
        <section className="flex flex-col gap-2" aria-labelledby="flow-warnings">
          <h3 id="flow-warnings" className="text-sm font-medium">
            {t('flows.panel.warnings')}
          </h3>
          {list(warnings, true)}
        </section>
      ) : null}
    </div>
  );
}

/** An arrow: where it goes, and a way to delete it. */
export function EdgePanel({
  from,
  to,
  disabled,
  onRemove,
  onClose,
}: {
  from: string;
  to: string;
  disabled: boolean;
  onRemove: () => void;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="flex flex-col gap-4" data-testid="edge-panel">
      <div className="flex items-center gap-2">
        <h2 className="min-w-0 flex-1 text-sm font-semibold">{t('flows.panel.edgeTitle')}</h2>
        <Button type="button" size="icon" variant="ghost" aria-label={t('flows.panel.close')} onClick={onClose}>
          <XIcon aria-hidden="true" />
        </Button>
      </div>
      <dl className="grid grid-cols-[auto_1fr] gap-x-3 gap-y-1 text-sm">
        <dt className="text-muted-foreground">{t('flows.panel.edgeFrom')}</dt>
        <dd>{from}</dd>
        <dt className="text-muted-foreground">{t('flows.panel.edgeTo')}</dt>
        <dd>{to}</dd>
      </dl>
      <Button type="button" variant="outline" size="sm" className="self-start" disabled={disabled} onClick={onRemove}>
        <Trash2Icon aria-hidden="true" />
        {t('flows.panel.removeEdge')}
      </Button>
    </div>
  );
}
