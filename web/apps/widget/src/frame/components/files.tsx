import { useEffect, useState } from 'preact/hooks';

import type { ApiFile } from '../api';
import { useController, useT } from '../use-controller';

const ACCEPT: Record<string, string> = {
  image: 'image/*',
  audio: 'audio/*',
  video: 'video/*',
  document: '.pdf,.txt,.csv,.doc,.docx,.xls,.xlsx,.ppt,.pptx,.odt,.ods,.odp',
  archive: '.zip',
};

/** What the file picker offers: only the kinds the inbox takes (spec 0029 P9). */
export function accept(kinds: string[] | undefined): string {
  return (kinds ?? [])
    .map((k) => ACCEPT[k])
    .filter(Boolean)
    .join(',');
}

export function size(locale: string, bytes: number): string {
  const [n, unit] = bytes >= 1048576 ? [bytes / 1048576, 'megabyte'] : [Math.max(bytes / 1024, 0.1), 'kilobyte'];
  return new Intl.NumberFormat(locale, { style: 'unit', unit, maximumFractionDigits: 1 }).format(n);
}

function Picture({ file }: { file: ApiFile }) {
  const [c] = useController();
  const [url, setUrl] = useState<string | null>(null);
  const [broken, setBroken] = useState(false);
  useEffect(() => {
    let live = true;
    c.fileUrl(file.id).then(
      (u) => live && setUrl(u),
      () => live && setBroken(true),
    );
    return () => {
      live = false;
    };
  }, [c, file.id]);
  if (broken) return <Chip file={file} />;
  return (
    <a class="pic" href={url ?? undefined} target="_blank" rel="noopener" aria-label={file.filename}>
      {url ? <img src={url} alt={file.filename} /> : <span class="pic-wait" />}
    </a>
  );
}

function Chip({ file }: { file: ApiFile }) {
  const [c, s] = useController();
  const t = useT();
  const ready = !file.status || file.status === 'ready';
  const download = async () => {
    try {
      const a = document.createElement('a');
      a.href = await c.fileUrl(file.id);
      a.download = file.filename;
      a.click();
    } catch {
      // The controller shows nothing: the chip stays for another try.
    }
  };
  return (
    <div class="chip">
      <span class="chip-name">{ready ? file.filename : t('files.unavailable')}</span>
      {ready && <span class="chip-size">{size(s.locale, file.size)}</span>}
      {ready && (
        <button
          type="button"
          class="icon"
          aria-label={t('files.download', { name: file.filename })}
          onClick={() => void download()}
        >
          <svg viewBox="0 0 24 24" width="16" height="16" aria-hidden="true" fill="currentColor">
            <path d="M11 4h2v9l3.5-3.5 1.4 1.4L12 16.8 6.1 10.9l1.4-1.4L11 13zM5 18h14v2H5z" />
          </svg>
        </button>
      )}
    </div>
  );
}

/** The files of a message: pictures inline, everything else as a chip to download. */
export function Files({ files }: { files: ApiFile[] }) {
  if (files.length === 0) return null;
  return (
    <div class="files">
      {files.map((f) =>
        f.kind === 'image' && (!f.status || f.status === 'ready') ? (
          <Picture key={f.id} file={f} />
        ) : (
          <Chip key={f.id} file={f} />
        ),
      )}
    </div>
  );
}

/** Files attached to the message being written, each with a way to take it out. */
export function Drafts() {
  const [c, s] = useController();
  const t = useT();
  if (s.drafts.length === 0) return null;
  return (
    <ul class="drafts" aria-live="polite">
      {s.drafts.map((d) => (
        <li key={d.key} class={d.state === 'failed' ? 'chip err' : 'chip'}>
          <span class="chip-name">{d.name}</span>
          {d.state === 'uploading' && <span class="chip-size">{t('files.uploading')}</span>}
          {d.state === 'failed' && <span class="chip-size">{t('files.failed')}</span>}
          <button
            type="button"
            class="icon"
            aria-label={t('files.remove', { name: d.name })}
            onClick={() => c.removeDraft(d.key)}
          >
            <svg viewBox="0 0 24 24" width="14" height="14" aria-hidden="true" fill="currentColor">
              <path d="M6.4 5 12 10.6 17.6 5 19 6.4 13.4 12l5.6 5.6-1.4 1.4-5.6-5.6L6.4 19 5 17.6l5.6-5.6L5 6.4z" />
            </svg>
          </button>
        </li>
      ))}
    </ul>
  );
}
