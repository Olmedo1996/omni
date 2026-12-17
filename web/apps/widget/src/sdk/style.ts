// Styles of the bubble and the panel, inside the loader's shadow root: nothing of the site's CSS
// reaches them and nothing of them reaches the site.

export function css(color: string, text: string, position: 'left' | 'right'): string {
  const side = position === 'left' ? 'left' : 'right';
  return `
:host{all:initial}
.b{position:fixed;${side}:20px;bottom:20px;width:56px;height:56px;border:0;border-radius:50%;background:${color};color:${text};cursor:pointer;display:grid;place-items:center;box-shadow:0 4px 16px rgba(0,0,0,.2);z-index:2147483000;transition:transform .15s ease}
.b:hover{transform:scale(1.05)}
.b:focus-visible{outline:3px solid ${color};outline-offset:3px}
.n{position:fixed;${side}:16px;bottom:62px;min-width:20px;height:20px;padding:0 6px;box-sizing:border-box;border-radius:10px;background:#d92d20;color:#fff;font:600 12px/20px system-ui,sans-serif;text-align:center;z-index:2147483001;pointer-events:none}
.n[hidden]{display:none}
.p{position:fixed;${side}:20px;bottom:88px;width:380px;height:min(640px,calc(100vh - 108px));border-radius:16px;overflow:hidden;box-shadow:0 8px 32px rgba(0,0,0,.24);z-index:2147483000;opacity:0;transform:translateY(8px);visibility:hidden;pointer-events:none;transition:opacity .15s ease,transform .15s ease,visibility 0s .15s}
.p.open{opacity:1;transform:none;visibility:visible;pointer-events:auto;transition:opacity .15s ease,transform .15s ease}
.p iframe{width:100%;height:100%;border:0;display:block;background:transparent}
@media (max-width:640px){.p{inset:0;width:auto;height:auto;border-radius:0}.b.open{display:none}}
@media (prefers-reduced-motion:reduce){.b,.p,.p.open{transition:none}}
`;
}
