import { Button } from '@omni/ui/components/button';
import { Link } from '@tanstack/react-router';
import { GripIcon, MicIcon, MicOffIcon, PhoneIcon, PhoneOffIcon, PhoneOutgoingIcon, XIcon } from 'lucide-react';
import { useCallback, useEffect, useRef, useState, useSyncExternalStore } from 'react';
import { useTranslation } from 'react-i18next';

import { useCurrentUser } from '@/modules/identity';
import { useContainer } from '@/shared/di/container-context';
import { loadLazyTexts } from '@/shared/i18n/lazy-texts';

import { type Call, elapsed, formatDuration, myOutgoing, ringingForMe } from '../../domain/calls';
import { CallProblemError } from '../../domain/errors';
import { useAcceptCall, useEndCall, useLiveCalls, useRejectCall } from '../hooks/queries';
import { outgoing } from '../outgoing';
import { CallRecorder, type RecorderDeps } from '../recorder';
import { startRing } from '../ring-tone';
import { CallSession, type MediaDeps, MicrophoneError } from '../webrtc';

const KEYPAD = ['1', '2', '3', '4', '5', '6', '7', '8', '9', '*', '0', '#'] as const;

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
 * person, with Answer and Decline, the call they are making while it rings at the customer's
 * phone (§9), and the call they are in, with its time, mute, keypad and hang up.
 */
export function CallDock({ media, recorder }: { media?: MediaDeps; recorder?: RecorderDeps } = {}) {
  const { t } = useTranslation();
  const container = useContainer();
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
  const [keypad, setKeypad] = useState(false);
  const [dialed, setDialed] = useState('');
  const me = useCurrentUser().data?.id;
  const pending = useSyncExternalStore(outgoing.subscribe, outgoing.get);
  // Whether the call this tab holds was still ringing at the customer's phone.
  const wasCalling = useRef(false);
  // The recording of the call this tab holds, when its inbox records calls (spec 0069 part 3).
  const recording = useRef<CallRecorder | null>(null);
  const remote = useRef<MediaStream | null>(null);
  const [recordState, setRecordState] = useState<'off' | 'on' | 'unsupported'>('off');
  const play = useCallback((stream: MediaStream) => {
    remote.current = stream;
    if (audio.current) audio.current.srcObject = stream;
    recording.current?.add(stream);
  }, []);
  // The recorder stops at once; it says the recording is complete once the hang-up is in.
  const stopRecording = useCallback(() => {
    const r = recording.current;
    recording.current = null;
    remote.current = null;
    setRecordState('off');
    void r?.finish();
  }, []);

  const calls = live.data ?? [];
  const ringing = ringingForMe(calls).slice(0, 3);
  const current = calls.find((c) => c.status === 'in_progress');
  const calling = myOutgoing(calls, me);

  // The «Llamar» button made the offer; once omni recorded the call, this window holds it.
  useEffect(() => {
    if (!pending || !calls.some((c) => c.id === pending.callId)) return;
    const s = outgoing.take(pending.callId);
    if (!s) return;
    session.current?.close();
    s.playOn(play);
    session.current = s;
    setNotice('');
    setSessionCall(pending.callId);
  }, [pending, calls, play]);

  // The customer's phone took the call: its answer connects the audio.
  const mine = calls.find((c) => c.id === sessionCall && c.direction === 'outbound');
  const customerAnswer = mine?.sdpAnswer;
  useEffect(() => {
    if (customerAnswer) void session.current?.accepted(customerAnswer);
  }, [customerAnswer]);
  useEffect(() => {
    if (calling && calling.id === sessionCall) wasCalling.current = true;
    if (current && current.id === sessionCall) wasCalling.current = false;
  }, [calling, current, sessionCall]);

  // Once the call is on, this tab records it if its inbox asks for it.
  const recordId = current && current.id === sessionCall && current.record ? current.id : null;
  useEffect(() => {
    if (!recordId || recording.current) return;
    const streams = [session.current?.microphone, remote.current].filter((s): s is MediaStream => !!s);
    const r = CallRecorder.start(recordId, streams, container.calls, recorder);
    recording.current = r;
    setRecordState(r ? 'on' : 'unsupported');
  }, [recordId, container.calls, recorder]);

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

  // The call ended (the customer hung up or did not answer, or the server ended it): the audio
  // goes away.
  useEffect(() => {
    const live = (c: Call) => c.id === sessionCall && (c.status === 'in_progress' || c.status === 'ringing');
    if (sessionCall && !connecting && !calls.some(live)) {
      stopRecording();
      session.current?.close();
      session.current = null;
      setSessionCall(null);
      setMuted(false);
      setKeypad(false);
      setDialed('');
      setNotice(t(wasCalling.current ? 'calls.dock.noAnswer' : 'calls.dock.ended'));
      wasCalling.current = false;
    }
  }, [calls, sessionCall, connecting, t, stopRecording]);

  useEffect(
    () => () => {
      void recording.current?.finish();
      session.current?.close();
    },
    [],
  );

  const answer = async (c: Call) => {
    if (!c.sdpOffer || connecting) return;
    setNotice('');
    setConnecting(c.id);
    const s = new CallSession(media);
    try {
      const sdp = await s.answer(c.sdpOffer, play);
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
    stopRecording();
    session.current?.close();
    session.current = null;
    wasCalling.current = false;
    setSessionCall(null);
    setMuted(false);
    setKeypad(false);
    setDialed('');
    end.mutate(c.id);
  };

  const press = (digit: string) => {
    session.current?.tone(digit);
    setDialed((d) => (d + digit).slice(-24));
  };

  const toggleMute = () => {
    const next = !muted;
    session.current?.setMuted(next);
    setMuted(next);
  };

  // biome-ignore lint/a11y/useMediaCaption: a live phone call has no caption track.
  const player = <audio ref={audio} autoPlay className="hidden" />;
  if (ringing.length === 0 && !current && !calling && !notice) {
    return player;
  }

  return (
    <section
      aria-label={t('calls.dock.title')}
      className="fixed inset-x-2 bottom-[max(1rem,env(safe-area-inset-bottom))] z-50 flex flex-col gap-2 sm:inset-x-auto sm:right-4 sm:w-80"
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
          {sessionCall === current.id && recordState === 'on' ? (
            <p className="flex items-center gap-1.5 font-medium text-destructive">
              <span aria-hidden="true" className="size-2 animate-pulse rounded-full bg-destructive" />
              {t('calls.dock.recording')}
            </p>
          ) : null}
          {sessionCall === current.id && recordState === 'unsupported' ? (
            <p className="text-muted-foreground">{t('calls.dock.cannotRecord')}</p>
          ) : null}
          <div className="mt-2 flex flex-wrap items-center gap-2">
            {sessionCall === current.id ? (
              <>
                <Button type="button" size="sm" variant="outline" onClick={toggleMute} aria-pressed={muted}>
                  {muted ? <MicOffIcon aria-hidden="true" /> : <MicIcon aria-hidden="true" />}
                  {muted ? t('calls.dock.unmute') : t('calls.dock.mute')}
                </Button>
                <Button
                  type="button"
                  size="sm"
                  variant="outline"
                  onClick={() => setKeypad((k) => !k)}
                  aria-pressed={keypad}
                  aria-expanded={keypad}
                >
                  <GripIcon aria-hidden="true" />
                  {t('calls.dock.keypad')}
                </Button>
              </>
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
          {keypad && sessionCall === current.id ? (
            <fieldset className="mt-2 flex flex-col gap-2">
              <legend className="sr-only">{t('calls.dock.keypad')}</legend>
              <output className="h-5 font-mono text-sm" aria-live="polite" aria-label={t('calls.dock.dialed')}>
                {dialed}
              </output>
              <div className="grid grid-cols-3 gap-1">
                {KEYPAD.map((d) => (
                  <Button
                    key={d}
                    type="button"
                    size="sm"
                    variant="secondary"
                    onClick={() => press(d)}
                    aria-label={t('calls.dock.tone', { digit: d })}
                  >
                    {d}
                  </Button>
                ))}
              </div>
            </fieldset>
          ) : null}
        </div>
      ) : null}
      {calling && !current ? (
        <div role="status" className="rounded-lg border bg-popover p-3 text-sm shadow-lg">
          <p className="flex items-center gap-2 text-muted-foreground">
            <PhoneOutgoingIcon aria-hidden="true" className="size-4" />
            {t('calls.dock.calling')}
          </p>
          <p className="font-medium">{calling.contactName}</p>
          <p className="text-muted-foreground">
            {calling.id === sessionCall ? t('calls.dock.callingHint') : t('calls.dock.elsewhere')}
          </p>
          <div className="mt-2 flex gap-2">
            <Button
              type="button"
              size="sm"
              variant="destructive"
              onClick={() => hangUp(calling)}
              disabled={end.isPending}
            >
              <PhoneOffIcon aria-hidden="true" />
              {t('calls.dock.cancel')}
            </Button>
          </div>
        </div>
      ) : null}
      {current || calling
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
