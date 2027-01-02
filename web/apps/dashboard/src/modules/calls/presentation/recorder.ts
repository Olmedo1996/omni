// Recording a call (spec 0069 part 3). The agent's browser mixes both voices, theirs from the
// microphone and the customer's from WhatsApp, and records the mix. Every few seconds a part
// goes to omni, so a closed tab loses little; once the call ends, the browser says the
// recording is complete and omni joins the parts into one audio, a note of the conversation.

import { RECORDING_PART_MAX, RECORDING_TYPES, type RecordingType } from '../domain/calls';
import { CallProblemError } from '../domain/errors';

/** How often the recorder hands a part over. */
const SLICE_MS = 5000;
/** Tries per part before it is left out. */
const TRIES = 3;
/** The hang-up may reach omni after the browser says the recording is complete: it says it again. */
const FINISH_TRIES = 5;
const FINISH_WAIT_MS = 1500;

/** The recorder of a mix of streams. */
export interface Mixer {
  /** Adds a stream to the mix, such as the customer's voice once it arrives. */
  add(stream: MediaStream): void;
  /** Stops recording; resolves after the last part was handed over. */
  stop(): Promise<void>;
}

export interface RecorderDeps {
  /** Starts recording the mix of the streams in a format omni keeps; null when the browser cannot. */
  start(
    streams: MediaStream[],
    onPart: (part: Blob) => void,
    sliceMs: number,
  ): { type: RecordingType; mixer: Mixer } | null;
  wait(ms: number): Promise<void>;
}

/** The format this browser records in: WebM with Opus in Chrome and Edge, Ogg in Firefox. */
export function recordingType(supported: (mime: string) => boolean): { mime: string; type: RecordingType } | null {
  for (const type of RECORDING_TYPES) {
    for (const mime of [`${type};codecs=opus`, type]) {
      if (supported(mime)) return { mime, type };
    }
  }
  return null;
}

export const browserRecorder: RecorderDeps = {
  start(streams, onPart, sliceMs) {
    if (typeof MediaRecorder === 'undefined' || typeof AudioContext === 'undefined') return null;
    const format = recordingType((m) => MediaRecorder.isTypeSupported(m));
    if (!format) return null;
    const ctx = new AudioContext();
    const out = ctx.createMediaStreamDestination();
    const added = new Set<string>();
    const add = (stream: MediaStream) => {
      if (added.has(stream.id) || stream.getAudioTracks().length === 0) return;
      added.add(stream.id);
      ctx.createMediaStreamSource(stream).connect(out);
    };
    for (const s of streams) add(s);
    const recorder = new MediaRecorder(out.stream, { mimeType: format.mime });
    recorder.ondataavailable = (e) => {
      if (e.data.size > 0) onPart(e.data);
    };
    recorder.start(sliceMs);
    return {
      type: format.type,
      mixer: {
        add,
        stop: () =>
          new Promise<void>((resolve) => {
            const done = () => {
              void ctx.close();
              resolve();
            };
            if (recorder.state === 'inactive') return done();
            recorder.addEventListener('stop', done, { once: true });
            recorder.stop();
          }),
      },
    };
  },
  wait: (ms) => new Promise((resolve) => setTimeout(resolve, ms)),
};

export interface RecordingApi {
  saveRecordingPart(id: string, n: number, type: RecordingType, data: Blob): Promise<void>;
  finishRecording(id: string): Promise<void>;
}

const notRecorded = (err: unknown) => err instanceof CallProblemError && err.code === 'not_recorded';

/** The recording of the call the person is in. */
export class CallRecorder {
  private n = 0;
  private sending: Promise<void> = Promise.resolve();
  private stopped = false;
  private refused = false;

  private constructor(
    private readonly callId: string,
    private readonly api: RecordingApi,
    private readonly deps: RecorderDeps,
    private readonly type: RecordingType,
    private readonly mixer: Mixer,
  ) {}

  /** Starts recording the call; null when this browser cannot record. */
  static start(
    callId: string,
    streams: MediaStream[],
    api: RecordingApi,
    deps: RecorderDeps = browserRecorder,
  ): CallRecorder | null {
    let rec: CallRecorder | null = null;
    const started = deps.start(streams, (part) => rec?.send(part), SLICE_MS);
    if (!started) return null;
    rec = new CallRecorder(callId, api, deps, started.type, started.mixer);
    return rec;
  }

  add(stream: MediaStream): void {
    if (!this.stopped) this.mixer.add(stream);
  }

  /** Stops recording and, once the call ended, says the recording is complete. */
  async finish(): Promise<void> {
    if (this.stopped) return;
    this.stopped = true;
    await this.mixer.stop();
    await this.sending;
    for (let i = 0; i < FINISH_TRIES; i++) {
      try {
        await this.api.finishRecording(this.callId);
        return;
      } catch (err) {
        if (!notRecorded(err)) return; // omni joins what arrived on its own
        await this.deps.wait(FINISH_WAIT_MS);
      }
    }
  }

  private send(part: Blob): void {
    const pieces: Blob[] = [];
    for (let at = 0; at < part.size; at += RECORDING_PART_MAX) pieces.push(part.slice(at, at + RECORDING_PART_MAX));
    for (const piece of pieces) {
      const n = this.n++;
      this.sending = this.sending.then(() => this.upload(n, piece));
    }
  }

  private async upload(n: number, data: Blob): Promise<void> {
    for (let i = 0; i < TRIES && !this.refused; i++) {
      try {
        await this.api.saveRecordingPart(this.callId, n, this.type, data);
        return;
      } catch (err) {
        // The call is not recorded, or no longer takes parts: nothing else would be kept.
        if (err instanceof CallProblemError) {
          this.refused = err.code === 'not_recorded' || err.code === 'recording_too_large';
          if (this.refused || err.code === 'recording_type') return;
        }
        await this.deps.wait(FINISH_WAIT_MS);
      }
    }
  }
}
