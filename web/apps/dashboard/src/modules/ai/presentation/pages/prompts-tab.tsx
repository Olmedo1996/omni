import { Badge } from '@omni/ui/components/badge';
import { Button } from '@omni/ui/components/button';
import { FormError, FormStatus } from '@omni/ui/components/form-alert';
import { Label } from '@omni/ui/components/label';
import { SelectField } from '@omni/ui/components/select-field';
import { Textarea } from '@omni/ui/components/textarea';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import { PROMPT_KEYS, type Prompt, type PromptKey } from '../../domain/ai';
import { useSavePrompt } from '../hooks/mutations';
import { useAiPrompts } from '../hooks/queries';
import { errorText } from '../view-models/messages';
import { Loading } from './loading';

/** The prompts of each action, editable, with a way back to omni's (spec 0040 §2.5). */
export function PromptsTab() {
  const { t } = useTranslation();
  const prompts = useAiPrompts();
  const [key, setKey] = useState<PromptKey>('improve');
  if (prompts.isPending) return <Loading />;
  if (prompts.isError) {
    return (
      <div role="alert" className="flex flex-col items-start gap-2 text-sm">
        {t('ai.loadError')}
        <Button type="button" size="sm" variant="outline" onClick={() => void prompts.refetch()}>
          {t('common.retry')}
        </Button>
      </div>
    );
  }
  const prompt = prompts.data.find((p) => p.key === key);
  return (
    <div className="flex flex-col gap-4">
      <SelectField
        id="ai-prompt-key"
        label={t('ai.prompts.which')}
        value={key}
        onValueChange={(v) => setKey(v as PromptKey)}
        options={PROMPT_KEYS.map((k) => ({
          value: k,
          label:
            t(`ai.prompts.names.${k}`) +
            (prompts.data.find((p) => p.key === k)?.custom ? ` · ${t('ai.prompts.custom')}` : ''),
        }))}
      />
      {prompt ? <PromptEditor key={`${prompt.key}:${prompt.custom}:${prompt.content.length}`} prompt={prompt} /> : null}
    </div>
  );
}

function PromptEditor({ prompt }: { prompt: Prompt }) {
  const { t } = useTranslation();
  const save = useSavePrompt();
  const [content, setContent] = useState(prompt.content);
  const [notice, setNotice] = useState('');
  const id = `ai-prompt-${prompt.key}`;
  return (
    <div className="flex flex-col gap-2">
      <div className="flex items-center gap-2">
        <Label htmlFor={id}>{t('ai.prompts.content')}</Label>
        {prompt.custom ? <Badge variant="outline">{t('ai.prompts.custom')}</Badge> : null}
      </div>
      <Textarea id={id} rows={10} maxLength={8000} value={content} onChange={(e) => setContent(e.target.value)} />
      <p className="text-xs text-muted-foreground">{t('ai.prompts.hint')}</p>
      {save.error ? <FormError message={errorText(t, save.error)} /> : null}
      {notice ? <FormStatus>{notice}</FormStatus> : null}
      <div className="flex justify-end gap-2">
        {prompt.custom ? (
          <Button
            type="button"
            variant="ghost"
            disabled={save.isPending}
            onClick={() =>
              save.mutate({ key: prompt.key, content: null }, { onSuccess: () => setNotice(t('ai.prompts.resetDone')) })
            }
          >
            {t('ai.prompts.reset')}
          </Button>
        ) : null}
        <Button
          type="button"
          disabled={save.isPending || content.trim() === '' || content === prompt.content}
          onClick={() => save.mutate({ key: prompt.key, content }, { onSuccess: () => setNotice(t('ai.saved')) })}
        >
          {t('ai.save')}
        </Button>
      </div>
    </div>
  );
}
