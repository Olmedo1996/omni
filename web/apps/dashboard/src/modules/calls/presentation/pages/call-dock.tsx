import { Button } from '@omni/ui/components/button';
import { Link } from '@tanstack/react-router';
import { MicIcon, MicOffIcon, PhoneIcon, PhoneOffIcon, XIcon } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { loadLazyTexts } from '@/shared/i18n/lazy-texts';

import { type Call, elapsed, formatDuration, ringingForMe } from '../../domain/calls';
import { CallProblemError } from '../../domain/errors';
import { useAcceptCall, useEndCall, useLiveCalls, useRejectCall } from '../hooks/queries';
import { startRing } from '../ring-tone';
import { CallSession, type MediaDeps, MicrophoneError } from '../webrtc';

loadLazyTexts();

const KNOWN = ['call_taken', 'call_ended', 'agent_busy', 'provider_failed', 'invalid_sdp'] as const;

function problemKey(err: unknown): `calls.dock.errors.${(typeof KNOWN)[number] | 'microphone' | 'generic'}` {
  if (err instanceof MicrophoneError) return 'calls.dock.errors.microphone';
  if (err instanceof CallProblemError) {
    const known = KNOWN.find((k) => k === err.code);
    if (known) return `calls.dock.errors.${known}`;
  }
  return 'calls.dock.errors.generic';
}

/**
 * The call window (spec 0069 §6), at the bottom right of every page: the calls ringing for the
 * person, with Answer and Decline, and the call they are in, with its time, mute and hang up.
 */
export function CallDock({ media }: { media?: MediaDeps } = {}) {
  const { t } = useTranslation();
  const live = useLiveCalls();
  const accept = useAcceptCall();
  const reject = useRejectCall();
  const end = useEndCall();
  const session = useRef<CallSession | null>(null);
  const audio = useRef<HTMLAudioElement | null>(null);
  const [sessionCall, setSessionCall] = useState<string | null>(null);
  const [connecting, setConnecting] = useState<string | null>(null);
  const [muted, setMuted] = useState(false);
  const [notice, setNotice] = useState('');
  const [now, setNow] = useState(() => new Date());

  const calls = live.data ?? [];
  const ringing = ringingForMe(calls).slice(0, 3);
  const current = calls.find((c) => c.status === 'in_progress');

  // The ring sounds while something rings and the person is not in a call.
  const shouldRing = ringing.length > 0 && !current && !connecting;
  useEffect(() => {
    if (!shouldRing) return;
    return startRing();
  }, [shouldRing]);

  // The clock of the call in progress.
  useEffect(() => {
    if (!current) return;
    const timer = setInterval(() => setNow(new Date()), 1000);
    return () => clearInterval(timer);
  }, [current]);

  // The call ended (the customer hung up, or the server ended it): the audio goes away.
  useEffect(() => {
    if (sessionCall && !connecting && !calls.some((c) => c.id === sessionCall && c.status === 'in_progress')) {
      session.current?.close();
      session.current = null;
      setSessionCall(null);
      setMuted(false);
      setNotice(t('calls.dock.ended'));
    }
  }, [calls, sessionCall, connecting, t]);

  useEffect(() => () => session.current?.close(), []);

  const answer = async (c: Call) => {
    if (!c.sdpOffer || connecting) return;
    setNotice('');
    setConnecting(c.id);
    const s = new CallSession(media);
    try {
      const sdp = await s.answer(c.sdpOffer, (stream) => {
        if (audio.current) audio.current.srcObject = stream;
      });
      await accept.mutateAsync({ id: c.id, sdpAnswer: sdp });
      session.current = s;
      setSessionCall(c.id);
    } catch (err) {
      s.close();
      setNotice(t(problemKey(err)));
    } finally {
      setConnecting(null);
    }
  };

  const hangUp = (c: Call) => {
    session.current?.close();
    session.current = null;
    setSessionCall(null);
    setMuted(false);
    end.mutate(c.id);
  };

  const toggleMute = () => {
    const next = !muted;
    session.current?.setMuted(next);
    setMuted(next);
  };

  // biome-ignore lint/a11y/useMediaCaption: a live phone call has no caption track.
  const player = <audio ref={audio} autoPlay className="hidden" />;
  if (ringing.length === 0 && !current && !notice) {
    return player;
  }

  return (
    <section
      aria-label={t('calls.dock.title')}
      className="fixed right-4 bottom-4 z-50 flex w-80 flex-col gap-2"
      data-testid="call-dock"
    >
      {/* biome-ignore lint/a11y/useMediaCaption: a live phone call has no captions to offer */}
      {player}
      {current ? (
        <div role="status" className="rounded-lg border bg-popover p-3 text-sm shadow-lg">
          <p className="font-medium">{current.contactName}</p>
          <p className="text-muted-foreground">
            {sessionCall === current.id
              ? `${t('calls.dock.inCall')} · ${formatDuration(elapsed(current, now))}`
              : t('calls.dock.elsewhere')}
          </p>
          <div className="mt-2 flex flex-wrap items-center gap-2">
            {sessionCall === current.id ? (
              <Button type="button" size="sm" variant="outline" onClick={toggleMute} aria-pressed={muted}>
                {muted ? <MicOffIcon aria-hidden="true" /> : <MicIcon aria-hidden="true" />}
                {muted ? t('calls.dock.unmute') : t('calls.dock.mute')}
              </Button>
            ) : null}
            <Button
              type="button"
              size="sm"
              variant="destructive"
              onClick={() => hangUp(current)}
              disabled={end.isPending}
            >
              <PhoneOffIcon aria-hidden="true" />
              {t('calls.dock.hangUp')}
            </Button>
            <Link
              to="/c/$conversationId"
              params={{ conversationId: current.conversationId }}
              className="text-sm underline-offset-4 hover:underline"
            >
              {t('calls.dock.open')}
            </Link>
          </div>
        </div>
      ) : null}
      {current
        ? null
        : ringing.map((c) => (
            <div
              key={c.id}
              role="alertdialog"
              aria-label={`${t('calls.dock.incoming')}: ${c.contactName}`}
              className="rounded-lg border bg-popover p-3 text-sm shadow-lg"
            >
              <p className="flex items-center gap-2 text-muted-foreground">
                <PhoneIcon aria-hidden="true" className="size-4" />
                {t('calls.dock.incoming')}
              </p>
              <p className="font-medium">{c.contactName}</p>
              <p className="text-muted-foreground">
                {t('calls.dock.from', { inbox: c.inboxName, number: c.conversationNumber })}
              </p>
              <div className="mt-2 flex gap-2">
                <Button type="button" size="sm" onClick={() => void answer(c)} disabled={connecting !== null}>
                  {connecting === c.id ? t('calls.dock.connecting') : t('calls.dock.answer')}
                </Button>
                <Button
                  type="button"
                  size="sm"
                  variant="outline"
                  onClick={() => reject.mutate(c.id)}
                  disabled={connecting !== null}
                >
                  {t('calls.dock.reject')}
                </Button>
              </div>
            </div>
          ))}
      {notice ? (
        <div role="status" className="flex items-start gap-2 rounded-lg border bg-popover p-3 text-sm shadow-lg">
          <p className="flex-1">{notice}</p>
          <Button
            type="button"
            size="icon"
            variant="ghost"
            onClick={() => setNotice('')}
            aria-label={t('calls.dock.dismiss')}
          >
            <XIcon aria-hidden="true" />
          </Button>
        </div>
      ) : null}
    </section>
  );
}
