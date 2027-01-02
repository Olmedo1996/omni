import { describe, expect, it } from 'vitest';

import { CallProblemError } from '../domain/errors';
import { CallRecorder, type Mixer, type RecorderDeps, type RecordingApi, recordingType } from './recorder';

// Spec 0069 part 3: the browser sends the recording of the call in numbered parts and says when
// it is complete.

function fakeDeps() {
  let onPart: (b: Blob) => void = () => {};
  const added: MediaStream[] = [];
  let stopped = false;
  const mixer: Mixer = {
    add: (s) => added.push(s),
    stop: async () => {
      stopped = true;
    },
  };
  const deps: RecorderDeps = {
    start: (streams, cb) => {
      added.push(...streams);
      onPart = cb;
      return { type: 'audio/webm', mixer };
    },
    wait: async () => {},
  };
  return { deps, emit: (b: Blob) => onPart(b), added, stopped: () => stopped };
}

function fakeApi(fail: (n: number) => Error | null = () => null) {
  const parts: { n: number; size: number }[] = [];
  const finished: string[] = [];
  let finishFails = 0;
  const api: RecordingApi = {
    saveRecordingPart: async (_id, n, _type, data) => {
      const err = fail(n);
      if (err) throw err;
      parts.push({ n, size: data.size });
    },
    finishRecording: async (id) => {
      if (finishFails > 0) {
        finishFails--;
        throw new CallProblemError('not_recorded');
      }
      finished.push(id);
    },
  };
  return { api, parts, finished, failFinish: (n: number) => (finishFails = n) };
}

const stream = { id: 's1' } as MediaStream;

describe('recordingType', () => {
  it('takes WebM with Opus first and Ogg where the browser only records that', () => {
    expect(recordingType(() => true)).toEqual({ mime: 'audio/webm;codecs=opus', type: 'audio/webm' });
    expect(recordingType((m) => m.startsWith('audio/ogg'))).toEqual({
      mime: 'audio/ogg;codecs=opus',
      type: 'audio/ogg',
    });
    expect(recordingType(() => false)).toBeNull();
  });
});

describe('CallRecorder', () => {
  it('sends the parts in order, splits a large one and says when it is complete', async () => {
    const d = fakeDeps();
    const a = fakeApi();
    a.failFinish(1); // the hang-up has not reached omni yet
    const rec = CallRecorder.start('call-1', [stream], a.api, d.deps);
    expect(rec).not.toBeNull();
    d.emit(new Blob(['uno']));
    d.emit(new Blob([new Uint8Array((1 << 20) + 5)]));
    rec?.add({ id: 's2' } as MediaStream);
    await rec?.finish();
    expect(a.parts).toEqual([
      { n: 0, size: 3 },
      { n: 1, size: 1 << 20 },
      { n: 2, size: 5 },
    ]);
    expect(d.added.map((s) => s.id)).toEqual(['s1', 's2']);
    expect(d.stopped()).toBe(true);
    expect(a.finished).toEqual(['call-1']);
    await rec?.finish();
    expect(a.finished).toEqual(['call-1']);
  });

  it('stops sending once omni says the call is not recorded', async () => {
    const d = fakeDeps();
    const a = fakeApi((n) => (n === 1 ? new CallProblemError('not_recorded') : null));
    const rec = CallRecorder.start('call-2', [stream], a.api, d.deps);
    d.emit(new Blob(['a']));
    d.emit(new Blob(['b']));
    d.emit(new Blob(['c']));
    await rec?.finish();
    expect(a.parts.map((p) => p.n)).toEqual([0]);
  });

  it('tries a part again after a network error', async () => {
    const d = fakeDeps();
    let failed = false;
    const a = fakeApi(() => {
      if (failed) return null;
      failed = true;
      return new Error('offline');
    });
    const rec = CallRecorder.start('call-3', [stream], a.api, d.deps);
    d.emit(new Blob(['a']));
    await rec?.finish();
    expect(a.parts.map((p) => p.n)).toEqual([0]);
  });

  it('records nothing in a browser that cannot', () => {
    const deps: RecorderDeps = { start: () => null, wait: async () => {} };
    expect(CallRecorder.start('call-4', [stream], fakeApi().api, deps)).toBeNull();
  });
});
