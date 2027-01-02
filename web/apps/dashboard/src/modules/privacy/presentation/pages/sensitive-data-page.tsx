import { Button } from '@omni/ui/components/button';
import { CheckboxField } from '@omni/ui/components/checkbox-field';
import { FIELD_GRID, Field, FieldDescription, FieldLabel } from '@omni/ui/components/field';
import { FormError, FormStatus } from '@omni/ui/components/form-alert';
import { PageContainer, PageHeader } from '@omni/ui/components/page-header';
import { SectionCard } from '@omni/ui/components/section-card';
import { Skeleton } from '@omni/ui/components/skeleton';
import { TextField } from '@omni/ui/components/text-field';
import { Textarea } from '@omni/ui/components/textarea';
import { PlusIcon, Trash2Icon } from 'lucide-react';
import { type FormEvent, useId, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { loadLazyTexts } from '@/shared/i18n/lazy-texts';
import { useDocumentTitle } from '@/shared/i18n/use-document-title';

import { PrivacyInvalidPatternError, PrivacyRateLimitedError, PrivacyVersionConflictError } from '../../domain/errors';
import {
  BUILTIN_RULES,
  type BuiltinRule,
  type CustomRule,
  checkCustomRules,
  MAX_CUSTOM_RULES,
  MAX_PATTERN,
  MAX_RULE_NAME,
  MAX_TEST_TEXT,
  type PrivacySettings,
} from '../../domain/privacy';
import { usePrivacySettings, useSavePrivacySettings, useTestPrivacyRules } from '../hooks/queries';
import { FoundKinds } from './found-kinds';
import { HistoryReviewSection } from './history-review';
import { RetentionSection } from './retention-section';

loadLazyTexts();

/** /settings/security/sensitive-data (spec 0066 §9): what omni hides before it stores a text. */
export function SensitiveDataPage() {
  const { t } = useTranslation();
  useDocumentTitle('privacy.title');
  const settings = usePrivacySettings();
  // Lives here: the form starts over with each saved version, and the notice must survive it.
  const [notice, setNotice] = useState('');
  return (
    <PageContainer>
      <PageHeader title={t('privacy.title')} description={t('privacy.description')} />
      {settings.isPending ? (
        <Skeleton className="h-64 w-full" aria-busy="true" />
      ) : settings.isError ? (
        <div role="alert" className="flex flex-col items-start gap-2 text-sm">
          {t('privacy.loadError')}
          <Button type="button" size="sm" variant="outline" onClick={() => void settings.refetch()}>
            {t('common.retry')}
          </Button>
        </div>
      ) : (
        <>
          <RulesForm key={settings.data.version} settings={settings.data} notice={notice} setNotice={setNotice} />
          <HistoryReviewSection />
          <RetentionSection />
        </>
      )}
    </PageContainer>
  );
}

function RulesForm({
  settings,
  notice,
  setNotice,
}: {
  settings: PrivacySettings;
  notice: string;
  setNotice: (n: string) => void;
}) {
  const { t } = useTranslation();
  const save = useSavePrivacySettings();
  const [rules, setRules] = useState<BuiltinRule[]>(settings.rules);
  const [custom, setCustom] = useState<CustomRule[]>(settings.custom);
  const [problems, setProblems] = useState<Record<number, string>>({});
  const toggle = (r: BuiltinRule, on: boolean) =>
    setRules((rs) => BUILTIN_RULES.filter((x) => (x === r ? on : rs.includes(x))));
  const setRule = (i: number, patch: Partial<CustomRule>) =>
    setCustom((cs) => cs.map((c, j) => (j === i ? { ...c, ...patch } : c)));

  const submit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    setNotice('');
    const found = Object.fromEntries(
      Object.entries(checkCustomRules(custom)).map(([i, p]) => [i, t(`privacy.problems.${p}`)]),
    );
    setProblems(found);
    if (Object.keys(found).length > 0) return;
    save.mutate(
      { rules, custom, version: settings.version },
      {
        onSuccess: () => setNotice(t('privacy.saved')),
        onError: (err) => {
          if (err instanceof PrivacyInvalidPatternError) setProblems({ [err.index]: t('privacy.problems.invalid') });
        },
      },
    );
  };
  const saveError =
    save.error instanceof PrivacyVersionConflictError
      ? t('privacy.conflict')
      : save.error && !(save.error instanceof PrivacyInvalidPatternError)
        ? t('privacy.error')
        : '';

  return (
    <form onSubmit={submit} className="flex flex-col gap-6" noValidate>
      <p className="text-sm text-muted-foreground">{t('privacy.warning')}</p>
      <SectionCard title={t('privacy.builtinTitle')} description={t('privacy.builtinDescription')}>
        {BUILTIN_RULES.map((r) => (
          <div key={r} className="flex flex-col gap-1">
            <CheckboxField
              id={`privacy-${r}`}
              label={t(`privacy.rules.${r}.label`)}
              checked={rules.includes(r)}
              onCheckedChange={(on) => toggle(r, on)}
            />
            <p className="ps-6 font-mono text-muted-foreground text-xs">{t(`privacy.rules.${r}.example`)}</p>
          </div>
        ))}
      </SectionCard>
      <SectionCard title={t('privacy.customTitle')} description={t('privacy.customDescription')}>
        {custom.length === 0 ? <p className="text-sm text-muted-foreground">{t('privacy.none')}</p> : null}
        {custom.map((c, i) => (
          <fieldset key={c.id || `new-${i}`} className="flex flex-col gap-2 rounded-md border p-3">
            <legend className="px-1 text-sm font-medium">{t('privacy.ruleN', { n: i + 1 })}</legend>
            <div className={FIELD_GRID}>
              <TextField
                id={`privacy-name-${i}`}
                label={t('privacy.name')}
                value={c.name}
                maxLength={MAX_RULE_NAME}
                onChange={(e) => setRule(i, { name: e.target.value })}
              />
              <TextField
                id={`privacy-pattern-${i}`}
                label={t('privacy.pattern')}
                className="font-mono"
                value={c.pattern}
                maxLength={MAX_PATTERN}
                hint={t('privacy.patternHint')}
                error={problems[i]}
                onChange={(e) => setRule(i, { pattern: e.target.value })}
              />
            </div>
            <div>
              <Button
                type="button"
                size="sm"
                variant="ghost"
                onClick={() => setCustom((cs) => cs.filter((_, j) => j !== i))}
                aria-label={t('privacy.remove', { n: i + 1 })}
              >
                <Trash2Icon aria-hidden="true" />
                {t('privacy.removeShort')}
              </Button>
            </div>
          </fieldset>
        ))}
        {custom.length < MAX_CUSTOM_RULES ? (
          <div>
            <Button
              type="button"
              size="sm"
              variant="outline"
              onClick={() => setCustom((cs) => [...cs, { id: '', name: '', pattern: '' }])}
            >
              <PlusIcon aria-hidden="true" />
              {t('privacy.add')}
            </Button>
          </div>
        ) : null}
      </SectionCard>
      <TryRules rules={rules} custom={custom} />
      <div className="flex flex-col items-start gap-2">
        <Button type="submit" disabled={save.isPending}>
          {t('privacy.save')}
        </Button>
        {saveError ? <FormError message={saveError} /> : null}
        {notice ? <FormStatus>{notice}</FormStatus> : null}
      </div>
    </form>
  );
}

function TryRules({ rules, custom }: { rules: BuiltinRule[]; custom: CustomRule[] }) {
  const { t } = useTranslation();
  const id = useId();
  const test = useTestPrivacyRules();
  const [text, setText] = useState('');
  const complete = custom.filter((c) => c.name.trim() && c.pattern.trim());
  return (
    <SectionCard title={t('privacy.testTitle')} description={t('privacy.testDescription')}>
      <Field>
        <FieldLabel htmlFor={id}>{t('privacy.testText')}</FieldLabel>
        <Textarea id={id} value={text} maxLength={MAX_TEST_TEXT} rows={3} onChange={(e) => setText(e.target.value)} />
      </Field>
      <div>
        <Button
          type="button"
          size="sm"
          variant="outline"
          disabled={!text.trim() || test.isPending}
          onClick={() => test.mutate({ text, rules, custom: complete })}
        >
          {t('privacy.testButton')}
        </Button>
      </div>
      {test.error instanceof PrivacyRateLimitedError ? <FormError message={t('privacy.rateLimited')} /> : null}
      {test.error instanceof PrivacyInvalidPatternError ? <FormError message={t('privacy.problems.invalid')} /> : null}
      {test.data ? (
        <div aria-live="polite" className="flex flex-col gap-1">
          <FieldDescription>{t('privacy.testResult')}</FieldDescription>
          <p className="whitespace-pre-wrap rounded-md bg-muted p-2 font-mono text-sm">{test.data.text}</p>
          {test.data.found.length > 0 ? (
            <FoundKinds kinds={test.data.found} />
          ) : (
            <p className="text-sm text-muted-foreground">{t('privacy.testNone')}</p>
          )}
        </div>
      ) : null}
    </SectionCard>
  );
}
