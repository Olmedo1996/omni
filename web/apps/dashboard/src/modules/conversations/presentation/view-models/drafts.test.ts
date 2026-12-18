import { describe, expect, it } from 'vitest';

import type { UploadedFile } from '../../domain/conversation';
import { addDrafts, canSend, type DraftFile, draftIds, markUnsupported, settleDraft } from './drafts';

const pick = (n: number, size = 10) => ({ key: `k${n}`, name: `f${n}.png`, size });
const up = (id: string): UploadedFile => ({
  id,
  kind: 'image',
  filename: `${id}.png`,
  contentType: 'image/png',
  size: 10,
});

describe('addDrafts', () => {
  it('keeps at most 10 files and counts the rest', () => {
    const r = addDrafts(
      [],
      Array.from({ length: 12 }, (_, i) => pick(i)),
      100,
    );
    expect(r.files).toHaveLength(10);
    expect(r.started).toHaveLength(10);
    expect(r.overCount).toBe(2);
    expect(r.files.every((f) => f.state === 'uploading')).toBe(true);
  });

  it('leaves out files over the size limit without uploading them', () => {
    const r = addDrafts([], [pick(1, 50), pick(2, 500)], 100);
    expect(r.files.map((f) => f.key)).toEqual(['k1']);
    expect(r.tooLarge).toEqual(['f2.png']);
  });
});

describe('settleDraft, canSend and draftIds', () => {
  it('sends only when nothing is uploading or marked', () => {
    let files: DraftFile[] = addDrafts([], [pick(1), pick(2)], 100).files;
    expect(canSend('', files)).toBe(false);
    files = settleDraft(files, 'k1', up('a'));
    expect(canSend('hola', files)).toBe(false);
    files = settleDraft(files, 'k2', up('b'));
    expect(canSend('', files)).toBe(true);
    expect(draftIds(files)).toEqual(['a', 'b']);

    const marked = markUnsupported(files, 'b');
    expect(marked.map((f) => f.unsupported)).toEqual([false, true]);
    expect(canSend('hola', marked)).toBe(false);
    expect(markUnsupported(files, null).every((f) => f.unsupported)).toBe(true);
  });

  it('a failed upload blocks sending until it is removed', () => {
    const files = settleDraft(addDrafts([], [pick(1)], 100).files, 'k1', { error: new Error('x') });
    expect(files[0]?.state).toBe('failed');
    expect(canSend('hola', files)).toBe(false);
    expect(canSend('hola', [])).toBe(true);
    expect(canSend('  ', [])).toBe(false);
  });
});
