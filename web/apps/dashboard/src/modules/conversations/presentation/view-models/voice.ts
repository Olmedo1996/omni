import { useEffect, useRef, useState } from 'react';

import { toOggOpus } from '@/shared/media/ogg-opus';

/** Spec 0084: how long a voice note may run; the recorder stops by itself. */
export const MAX_VOICE_MS = 15 * 60_000;

export type VoiceState =
  | { step: 'idle' }
  | { step: 'recording'; startedAt: number }
  | { step: 'recorded'; file: File; url: string; ms: number }
  | { step: 'failed'; reason: 'denied' | 'unsupported' };

/** The formats the browser may record in, the one channels play best first. */
const FORMATS = ['audio/ogg;codecs=opus', 'audio/webm;codecs=opus', 'audio/webm', 'audio/mp4'];

/** Whether this browser can record a voice note at all. */
export function canRecordVoice(): boolean {
  return (
    typeof MediaRecorder !== 'undefined' &&
    typeof navigator !== 'undefined' &&
    typeof navigator.mediaDevices?.getUserMedia === 'function' &&
    FORMATS.some((f) => MediaRecorder.isTypeSupported(f))
  );
}

function duration(ms: number): string {
  const s = Math.max(0, Math.round(ms / 1000));
  return `${Math.floor(s / 60)}-${String(s % 60).padStart(2, '0')}`;
}

/** The file a recording becomes: Ogg with Opus where it can, as WhatsApp and Telegram take it. */
export async function voiceFile(blob: Blob, ms: number, now: Date): Promise<File> {
  const stamp = `${now.getFullYear()}${String(now.getMonth() + 1).padStart(2, '0')}${String(now.getDate()).padStart(2, '0')}`;
  const base = `nota-de-voz-${stamp}-${duration(ms)}`;
  const ogg = toOggOpus(new Uint8Array(await blob.arrayBuffer()), blob.type);
  if (ogg) return new File([ogg as Uint8Array<ArrayBuffer>], `${base}.ogg`, { type: 'audio/ogg' });
  // Safari records AAC in MP4, which the channels take as audio.
  return new File([blob], `${base}.m4a`, { type: 'audio/mp4' });
}

/** The microphone of the composer: record, listen and keep, or throw away. */
export function useVoiceRecorder() {
  const [state, setState] = useState<VoiceState>({ step: 'idle' });
  const recorder = useRef<MediaRecorder | null>(null);
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  const discard = useRef(false);

  const release = () => {
    clearTimeout(timer.current);
    for (const t of recorder.current?.stream.getTracks() ?? []) t.stop();
    recorder.current = null;
  };

  // Leaving the conversation while recording throws the recording away and frees the microphone.
  useEffect(
    () => () => {
      discard.current = true;
      const r = recorder.current;
      r?.stop();
      for (const t of r?.stream.getTracks() ?? []) t.stop();
      clearTimeout(timer.current);
    },
    [],
  );
  useEffect(() => {
    if (state.step !== 'recorded') return;
    const url = state.url;
    return () => URL.revokeObjectURL(url);
  }, [state]);

  const start = async () => {
    if (!canRecordVoice()) {
      setState({ step: 'failed', reason: 'unsupported' });
      return;
    }
    let stream: MediaStream;
    try {
      stream = await navigator.mediaDevices.getUserMedia({ audio: true });
    } catch {
      setState({ step: 'failed', reason: 'denied' });
      return;
    }
    const mimeType = FORMATS.find((f) => MediaRecorder.isTypeSupported(f));
    const r = new MediaRecorder(stream, mimeType ? { mimeType } : undefined);
    const parts: Blob[] = [];
    const startedAt = Date.now();
    discard.current = false;
    r.ondataavailable = (e) => {
      if (e.data.size > 0) parts.push(e.data);
    };
    r.onstop = () => {
      release();
      if (discard.current) return;
      const ms = Date.now() - startedAt;
      const blob = new Blob(parts, { type: r.mimeType || mimeType || 'audio/webm' });
      void voiceFile(blob, ms, new Date()).then((file) =>
        setState({ step: 'recorded', file, url: URL.createObjectURL(file), ms }),
      );
    };
    recorder.current = r;
    r.start();
    timer.current = setTimeout(() => r.stop(), MAX_VOICE_MS);
    setState({ step: 'recording', startedAt });
  };

  const stop = () => recorder.current?.stop();

  const cancel = () => {
    discard.current = true;
    recorder.current?.stop();
    release();
    setState({ step: 'idle' });
  };

  return { state, start, stop, cancel, reset: () => setState({ step: 'idle' }) };
}
