// Browser actions on the backup codes: copy, save as a file and print. Not a component: the
// pages call them with the codes they hold.
import { backupCodesFile } from '../../domain/mfa';

export async function copyCodes(codes: string[]): Promise<void> {
  await navigator.clipboard.writeText(codes.join('\n'));
}

export function downloadCodes(title: string, codes: string[]): void {
  const url = URL.createObjectURL(new Blob([backupCodesFile(title, codes)], { type: 'text/plain' }));
  const a = document.createElement('a');
  a.href = url;
  a.download = 'omni-backup-codes.txt';
  a.click();
  URL.revokeObjectURL(url);
}

export function printCodes(): void {
  window.print();
}
