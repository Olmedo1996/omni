/**
 * The document of the frame that shows a mail (spec 0035 §6). The HTML was sanitized by the
 * server; the frame adds a second wall: no scripts, no same origin (the sandbox), and a
 * Content-Security-Policy that loads nothing from the internet until the agent asks for the
 * images. Links open in a new tab without telling the sender where they came from.
 */
export function emailFrameDocument(html: string, loadImages: boolean): string {
  const images = loadImages ? 'data: cid: https: http:' : 'data: cid:';
  const csp = `default-src 'none'; img-src ${images}; style-src 'unsafe-inline'; font-src data:`;
  return [
    '<!doctype html><html><head><meta charset="utf-8">',
    `<meta http-equiv="Content-Security-Policy" content="${csp}">`,
    '<meta name="referrer" content="no-referrer">',
    '<base target="_blank">',
    '<style>body{margin:8px;font:14px/1.5 system-ui,sans-serif;color:#111;background:#fff;word-wrap:break-word}',
    'img{max-width:100%;height:auto}blockquote{margin:0 0 0 8px;padding-left:8px;border-left:2px solid #ccc;color:#555}</style>',
    '</head><body>',
    html,
    '</body></html>',
  ].join('');
}
