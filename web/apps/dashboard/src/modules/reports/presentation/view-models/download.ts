/** Saves text as a file through the browser (the CSV of a report, spec 0033 §7). */
export function downloadText(name: string, text: string, type = 'text/csv;charset=utf-8') {
  // A BOM so spreadsheets read accents right.
  const blob = new Blob(['\uFEFF', text], { type });
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = name;
  document.body.append(a);
  a.click();
  a.remove();
  URL.revokeObjectURL(url);
}
