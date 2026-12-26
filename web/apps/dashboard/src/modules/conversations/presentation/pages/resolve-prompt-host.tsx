import { useTranslation } from 'react-i18next';

import { ResolveDialog } from '@/modules/attributes';
import { useSetResolved } from '../hooks/mutations';
import { useConversation } from '../hooks/queries';
import { closeResolvePrompt, type ResolvePrompt, useResolvePrompt } from '../hooks/resolve-prompt';
import { errorMessage } from '../view-models/messages';

/**
 * Shows «Completa para resolver» when «Resolver» found required attributes empty (spec 0053), from
 * the header, the row menu or the palette alike. Resolving sends the values in the same step.
 */
export function ResolvePromptHost({ onResolved }: { onResolved?: (id: string) => void }) {
  const prompt = useResolvePrompt();
  return prompt ? (
    <Prompt key={`${prompt.id}:${prompt.keys.join(',')}`} prompt={prompt} onResolved={onResolved} />
  ) : null;
}

function Prompt({ prompt, onResolved }: { prompt: ResolvePrompt; onResolved?: (id: string) => void }) {
  const { t } = useTranslation();
  const conv = useConversation(prompt.id);
  const resolve = useSetResolved(prompt.id);
  if (!conv.data) return null;
  const c = conv.data;
  return (
    <ResolveDialog
      keys={prompt.keys}
      values={c.customAttributes}
      busy={resolve.isPending}
      error={resolve.error ? errorMessage(t, resolve.error) : undefined}
      onCancel={closeResolvePrompt}
      onResolve={(attributes) =>
        resolve.mutate(
          { resolved: true, version: c.version, attributes },
          {
            onSuccess: () => {
              closeResolvePrompt();
              onResolved?.(c.id);
            },
          },
        )
      }
    />
  );
}
