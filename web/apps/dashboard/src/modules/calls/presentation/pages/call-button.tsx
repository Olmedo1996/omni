import { Button } from '@omni/ui/components/button';
import { PhoneIcon, PhoneOutgoingIcon } from 'lucide-react';
import { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { loadLazyTexts } from '@/shared/i18n/lazy-texts';

import { CallProblemError } from '../../domain/errors';
import { useCallPermission, useRequestCallPermission, useStartCall } from '../hooks/queries';
import { outgoing } from '../outgoing';
import { CallSession, type MediaDeps, MicrophoneError } from '../webrtc';

loadLazyTexts();

const PROBLEMS = [
  'call_permission_needed',
  'permission_recently_requested',
  'agent_busy',
  'calls_off',
  'no_whatsapp_number',
  'provider_failed',
  'provider_rejected',
] as const;

function problemKey(err: unknown): `calls.call.errors.${(typeof PROBLEMS)[number] | 'microphone' | 'generic'}` {
  if (err instanceof MicrophoneError) return 'calls.call.errors.microphone';
  const code = err instanceof CallProblemError ? PROBLEMS.find((p) => p === err.code) : undefined;
  return `calls.call.errors.${code ?? 'generic'}`;
}

/**
 * «Llamar» in a WhatsApp conversation (spec 0069 §9): the customer must allow the business to
 * call them first, so until they do it asks for permission (once a day), then says it waits for
 * their answer. Alt+L calls when it can.
 */
export function ConversationCallButton({ conversationId, media }: { conversationId: string; media?: MediaDeps }) {
  const { t } = useTranslation();
  const permission = useCallPermission(conversationId);
  const request = useRequestCallPermission(conversationId);
  const start = useStartCall();
  const [problem, setProblem] = useState('');
  const [starting, setStarting] = useState(false);
  const p = permission.data;

  const call = useCallback(async () => {
    if (starting) return;
    setProblem('');
    setStarting(true);
    const session = new CallSession(media);
    try {
      const sdp = await session.offer(() => {});
      const c = await start.mutateAsync({ conversationId, sdpOffer: sdp });
      outgoing.set(c.id, session);
    } catch (err) {
      session.close();
      setProblem(t(problemKey(err)));
      if (err instanceof CallProblemError && err.code === 'call_permission_needed') void permission.refetch();
    } finally {
      setStarting(false);
    }
  }, [conversationId, media, permission, start, starting, t]);

  const canCall = p?.enabled === true && p.canCall;
  useEffect(() => {
    if (!canCall) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.altKey && !e.ctrlKey && !e.metaKey && e.code === 'KeyL') {
        e.preventDefault();
        void call();
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [canCall, call]);

  if (!p?.enabled) return null;
  let action: React.ReactNode = null;
  if (p.canCall) {
    action = (
      <Button
        type="button"
        size="sm"
        variant="outline"
        onClick={() => void call()}
        disabled={starting}
        aria-keyshortcuts="Alt+L"
        title={t('calls.call.shortcut')}
      >
        <PhoneOutgoingIcon aria-hidden="true" />
        {starting ? t('calls.call.starting') : t('calls.call.call')}
      </Button>
    );
  } else if (p.canRequest) {
    action = (
      <Button
        type="button"
        size="sm"
        variant="outline"
        disabled={request.isPending}
        onClick={() => {
          setProblem('');
          request.mutate(undefined, { onError: (err) => setProblem(t(problemKey(err))) });
        }}
      >
        <PhoneIcon aria-hidden="true" />
        {t('calls.call.ask')}
      </Button>
    );
  } else if (p.status === 'requested') {
    action = <span className="text-xs text-muted-foreground">{t('calls.call.waiting')}</span>;
  } else if (p.status === 'rejected') {
    action = <span className="text-xs text-muted-foreground">{t('calls.call.refused')}</span>;
  }
  return (
    <span className="flex items-center gap-2" data-testid="conversation-call">
      {action}
      {problem ? (
        <span role="alert" className="text-xs text-destructive">
          {problem}
        </span>
      ) : null}
    </span>
  );
}
