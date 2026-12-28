import { Button } from '@omni/ui/components/button';
import { CheckboxField } from '@omni/ui/components/checkbox-field';
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@omni/ui/components/dialog';
import { Label } from '@omni/ui/components/label';
import { Textarea } from '@omni/ui/components/textarea';
import { useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { loadLazyTexts } from '@/shared/i18n/lazy-texts';
import { previewRedaction, selectionRange, type TextRange } from '../../domain/manual';

loadLazyTexts();

export interface RedactChoice {
  ranges: TextRange[];
  allText: boolean;
  attachmentIds: string[];
}

/**
 * «Ocultar datos» of a message (spec 0066 §4.5): the person selects parts of the text, or all of it,
 * and the files, sees how it stays and confirms. What is hidden cannot be undone.
 */
export function RedactMessageDialog({
  text,
  files,
  open,
  onOpenChange,
  onRedact,
}: {
  text: string;
  files: readonly { id: string; name: string }[];
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** Resolves when it is done; a rejection keeps the dialog open. */
  onRedact: (choice: RedactChoice) => Promise<void>;
}) {
  const { t } = useTranslation();
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent closeLabel={t('privacy.manual.cancel')}>
        <DialogTitle>{t('privacy.manual.title')}</DialogTitle>
        <DialogDescription>{t('privacy.manual.warning')}</DialogDescription>
        {open ? (
          <RedactForm text={text} files={files} onCancel={() => onOpenChange(false)} onRedact={onRedact} />
        ) : null}
      </DialogContent>
    </Dialog>
  );
}

function RedactForm({
  text,
  files,
  onCancel,
  onRedact,
}: {
  text: string;
  files: readonly { id: string; name: string }[];
  onCancel: () => void;
  onRedact: (choice: RedactChoice) => Promise<void>;
}) {
  const { t } = useTranslation();
  const id = useId();
  const area = useRef<HTMLTextAreaElement>(null);
  const [ranges, setRanges] = useState<TextRange[]>([]);
  const [allText, setAllText] = useState(false);
  const [chosen, setChosen] = useState<string[]>([]);
  const [busy, setBusy] = useState(false);
  const nothing = !allText && ranges.length === 0 && chosen.length === 0;
  const addSelection = () => {
    const el = area.current;
    if (!el) return;
    const r = selectionRange(text, el.selectionStart, el.selectionEnd);
    if (r) setRanges((list) => [...list, r]);
  };
  const submit = () => {
    if (nothing || busy) return;
    setBusy(true);
    onRedact({ ranges: allText ? [] : ranges, allText, attachmentIds: chosen }).then(onCancel, () => setBusy(false));
  };
  return (
    <div className="flex flex-col gap-4">
      {text !== '' ? (
        <>
          <div className="flex flex-col gap-2">
            <Label htmlFor={`${id}-text`}>{t('privacy.manual.textLabel')}</Label>
            <Textarea
              id={`${id}-text`}
              ref={area}
              value={text}
              readOnly
              rows={Math.min(8, Math.max(3, text.split('\n').length))}
            />
            <div className="flex flex-wrap items-center gap-2">
              <Button type="button" size="sm" variant="secondary" disabled={allText} onClick={addSelection}>
                {t('privacy.manual.addSelection')}
              </Button>
              {ranges.length > 0 ? (
                <Button type="button" size="sm" variant="ghost" onClick={() => setRanges([])}>
                  {t('privacy.manual.clearSelection')}
                </Button>
              ) : null}
            </div>
            <CheckboxField
              id={`${id}-all`}
              label={t('privacy.manual.allText')}
              checked={allText}
              onCheckedChange={setAllText}
            />
          </div>
          <div className="flex flex-col gap-1">
            <span className="text-sm font-medium">{t('privacy.manual.preview')}</span>
            <p
              className="whitespace-pre-wrap break-words rounded-md border bg-muted/40 p-2 text-sm"
              data-testid="redact-preview"
            >
              {previewRedaction(text, ranges, allText)}
            </p>
          </div>
        </>
      ) : null}
      {files.length > 0 ? (
        <fieldset className="flex flex-col gap-2">
          <legend className="mb-1 text-sm font-medium">{t('privacy.manual.files')}</legend>
          {files.map((f) => (
            <CheckboxField
              key={f.id}
              id={`${id}-${f.id}`}
              label={f.name}
              checked={chosen.includes(f.id)}
              onCheckedChange={(on) => setChosen((list) => (on ? [...list, f.id] : list.filter((x) => x !== f.id)))}
            />
          ))}
        </fieldset>
      ) : null}
      <div className="flex justify-end gap-2">
        <Button type="button" variant="ghost" onClick={onCancel}>
          {t('privacy.manual.cancel')}
        </Button>
        <Button type="button" variant="destructive" disabled={nothing || busy} onClick={submit}>
          {t('privacy.manual.confirm')}
        </Button>
      </div>
    </div>
  );
}
