// The files of the message being written (spec 0029 §9): pure state, so the rules have tests.

import { MAX_FILES_PER_MESSAGE, type UploadedFile } from '../../domain/conversation';

export type DraftState = 'uploading' | 'ready' | 'failed';

export interface DraftFile {
  /** Local key: the same file can be added twice. */
  key: string;
  name: string;
  size: number;
  state: DraftState;
  /** Set once uploaded. */
  uploaded: UploadedFile | null;
  /** Why the upload failed (a domain error), or why the file cannot go: `too_large` before uploading. */
  error: unknown;
  /** The channel said it cannot send this file: remove it to send. */
  unsupported: boolean;
}

export interface Picked {
  key: string;
  name: string;
  size: number;
}

/** What adding files left out: those over the limit of the message and those over the size limit. */
export interface AddResult {
  files: DraftFile[];
  /** The files that start uploading now. */
  started: Picked[];
  overCount: number;
  tooLarge: string[];
}

/** Adds what the person picked, dropped or pasted, keeping at most 10 and leaving out files over the limit. */
export function addDrafts(current: readonly DraftFile[], picked: readonly Picked[], maxBytes: number): AddResult {
  const files = [...current];
  const started: Picked[] = [];
  const tooLarge: string[] = [];
  let overCount = 0;
  for (const p of picked) {
    if (maxBytes > 0 && p.size > maxBytes) {
      tooLarge.push(p.name);
      continue;
    }
    if (files.length >= MAX_FILES_PER_MESSAGE) {
      overCount++;
      continue;
    }
    files.push({ ...p, state: 'uploading', uploaded: null, error: null, unsupported: false });
    started.push(p);
  }
  return { files, started, overCount, tooLarge };
}

/** Puts the result of one upload in its place; a removed file stays removed. */
export function settleDraft(
  files: readonly DraftFile[],
  key: string,
  result: UploadedFile | { error: unknown },
): DraftFile[] {
  return files.map((f) =>
    f.key !== key
      ? f
      : 'error' in result
        ? { ...f, state: 'failed', error: result.error }
        : { ...f, state: 'ready', uploaded: result, error: null },
  );
}

/** Marks the file the channel cannot send; without an id (an older backend) every file. */
export function markUnsupported(files: readonly DraftFile[], attachmentId: string | null): DraftFile[] {
  return files.map((f) => (attachmentId === null || f.uploaded?.id === attachmentId ? { ...f, unsupported: true } : f));
}

/** Whether the message can go: some text or a file, nothing still uploading and nothing to remove first. */
export function canSend(text: string, files: readonly DraftFile[]): boolean {
  if (files.some((f) => f.state !== 'ready' || f.unsupported)) return false;
  return text.trim() !== '' || files.length > 0;
}

/** The uploads to send, in the order they were added. */
export const draftIds = (files: readonly DraftFile[]): string[] =>
  files.flatMap((f) => (f.state === 'ready' && f.uploaded ? [f.uploaded.id] : []));
