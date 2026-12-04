import { createServer, request as httpRequest } from 'node:http';
import { createReadStream, statSync } from 'node:fs';
import { extname, resolve, sep } from 'node:path';
import { pathToFileURL } from 'node:url';

const root = resolve('dist');
const port = Number(process.env.PORT || 3000);
const apiTarget = new URL(process.env.API_TARGET || 'http://api:8080');
const types = {
  '.css': 'text/css; charset=utf-8', '.html': 'text/html; charset=utf-8',
  '.ico': 'image/x-icon', '.jpeg': 'image/jpeg', '.jpg': 'image/jpeg',
  '.js': 'text/javascript; charset=utf-8', '.json': 'application/json; charset=utf-8',
  '.png': 'image/png', '.svg': 'image/svg+xml', '.txt': 'text/plain; charset=utf-8',
  '.webp': 'image/webp', '.woff2': 'font/woff2',
};

function harden(response) {
  response.setHeader('X-Content-Type-Options', 'nosniff');
  response.setHeader('X-Frame-Options', 'DENY');
  response.setHeader('Referrer-Policy', 'strict-origin-when-cross-origin');
}

export function createApiProxyTarget(requestTarget, configuredTarget) {
  if (typeof requestTarget !== 'string' || !requestTarget.startsWith('/') ||
      requestTarget.startsWith('//') || requestTarget.includes('\\')) return null;
  let parsed;
  try { parsed = new URL(requestTarget, 'http://frontend.local'); } catch { return null; }
  if (parsed.origin !== 'http://frontend.local') return null;
  const target = new URL(`${parsed.pathname}${parsed.search}`, configuredTarget);
  return target.origin === configuredTarget.origin ? target : null;
}

const isEntrypoint = process.argv[1] &&
  import.meta.url === pathToFileURL(resolve(process.argv[1])).href;

if (isEntrypoint) createServer((incoming, outgoing) => {
  harden(outgoing);
  const target = createApiProxyTarget(incoming.url || '/', apiTarget);
  if (!target) {
    outgoing.writeHead(400, { 'Content-Type': 'text/plain; charset=utf-8', 'Cache-Control': 'no-store' });
    outgoing.end('Bad request');
    return;
  }
  const pathname = target.pathname;
  if (pathname === '/healthz') {
    outgoing.writeHead(200, { 'Content-Type': 'text/plain; charset=utf-8', 'Cache-Control': 'no-store' });
    outgoing.end('ok\n');
    return;
  }

  if (pathname.startsWith('/api/') || pathname === '/health') {
    const headers = { ...incoming.headers, host: apiTarget.host };
    headers['x-forwarded-for'] = [incoming.headers['x-forwarded-for'], incoming.socket.remoteAddress].filter(Boolean).join(', ');
    const proxy = httpRequest(target, { method: incoming.method, headers, timeout: 130_000 }, upstream => {
      outgoing.writeHead(upstream.statusCode || 502, upstream.headers);
      upstream.pipe(outgoing);
    });
    proxy.on('timeout', () => proxy.destroy(new Error('API request timed out')));
    proxy.on('error', () => {
      if (!outgoing.headersSent) outgoing.writeHead(502, { 'Content-Type': 'application/json; charset=utf-8', 'Cache-Control': 'no-store' });
      if (!outgoing.destroyed) outgoing.end('{"error":"Layanan API belum dapat dihubungi"}');
    });
    incoming.pipe(proxy);
    return;
  }

  let requested;
  try { requested = decodeURIComponent(pathname); } catch {
    outgoing.writeHead(400); outgoing.end('Bad request'); return;
  }
  let file = resolve(root, `.${requested}`);
  if (file !== root && !file.startsWith(root + sep)) {
    outgoing.writeHead(403); outgoing.end('Forbidden'); return;
  }
  try { if (!statSync(file).isFile()) file = resolve(root, 'index.html'); } catch { file = resolve(root, 'index.html'); }
  const contentType = types[extname(file).toLowerCase()] || 'application/octet-stream';
  outgoing.setHeader('Content-Type', contentType);
  outgoing.setHeader('Cache-Control', file.includes(`${sep}assets${sep}`) ? 'public, max-age=31536000, immutable' : 'no-cache');
  if (incoming.method === 'HEAD') { outgoing.writeHead(200); outgoing.end(); return; }
  createReadStream(file).on('error', () => { if (!outgoing.headersSent) outgoing.writeHead(404); outgoing.end(); }).pipe(outgoing);
}).listen(port, '0.0.0.0', () => process.stdout.write(`Frontend Dasbor KSA aktif pada port ${port}\n`));
