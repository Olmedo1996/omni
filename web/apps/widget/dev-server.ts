import { build, type Plugin } from 'vite';

/**
 * Development only: serves the widget's two URLs as the API does in production. /widget/frame is
 * frame.html (Vite transforms it), and /widget/sdk.js is built on each request as the IIFE that
 * sites load with a classic script tag.
 */
export function devWidget(): Plugin {
  return {
    name: 'omni-dev-widget',
    apply: 'serve',
    configureServer(server) {
      server.middlewares.use(async (req, res, next) => {
        const path = req.url?.split('?')[0];
        if (path === '/widget/frame') {
          req.url = `/widget/frame.html${req.url?.slice(path.length) ?? ''}`;
          return next();
        }
        if (path !== '/widget/sdk.js') return next();
        try {
          const out = await build({
            configFile: new URL('./vite.sdk.config.ts', import.meta.url).pathname,
            logLevel: 'silent',
            build: { write: false, minify: false },
          });
          const outputs = Array.isArray(out) ? out : [out];
          const chunk = outputs
            .flatMap((o) => ('output' in o ? o.output : []))
            .find((o) => o.type === 'chunk' && o.fileName === 'sdk.js');
          res.setHeader('Content-Type', 'text/javascript; charset=utf-8');
          res.setHeader('Cache-Control', 'no-store');
          res.end(chunk && 'code' in chunk ? chunk.code : '');
        } catch (e) {
          next(e);
        }
      });
    },
  };
}
