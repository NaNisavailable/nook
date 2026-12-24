import type { NetworkMode, ServiceItem } from '../types';

const MODE_OVERRIDE_KEY = 'nook-network-override';

function isPrivateHostname(host: string): boolean {
  const h = host.trim().toLowerCase().replace(/^\[|\]$/g, '');
  if (!h) return true;
  if (h === 'localhost' || h === '127.0.0.1' || h === '::1' || h.endsWith('.local')) {
    return true;
  }
  if (/^192\.168\.\d+\.\d+$/.test(h)) return true;
  if (/^10\.\d+\.\d+\.\d+$/.test(h)) return true;
  const m172 = h.match(/^172\.(\d+)\.\d+\.\d+$/);
  if (m172) {
    const second = Number(m172[1]);
    if (second >= 16 && second <= 31) return true;
  }
  return false;
}

export function detectNetworkModeForHost(
  hostname: string,
  serverHint?: NetworkMode
): NetworkMode {
  const host = hostname.trim().toLowerCase();
  if (host.endsWith('.nas') || host.endsWith('.ts.net')) {
    return 'remote';
  }
  if (host && isPrivateHostname(host)) {
    return 'lan';
  }
  if (serverHint === 'lan' || serverHint === 'remote') {
    return serverHint;
  }
  return 'remote';
}

export function detectClientNetworkMode(serverHint?: NetworkMode): NetworkMode {
  const host = typeof window !== 'undefined' ? window.location.hostname : '';
  return detectNetworkModeForHost(host, serverHint);
}

// Manual override is bound to the hostname it was set on: switching the
// entry point (e.g. 192.168.x -> home.nas) re-runs auto detection instead
// of sticking to a mode chosen for a different host.
export function readModeOverride(): NetworkMode | null {
  try {
    const raw = sessionStorage.getItem(MODE_OVERRIDE_KEY);
    if (!raw) return null;
    const parsed = JSON.parse(raw) as { host?: unknown; mode?: unknown };
    const host = typeof window !== 'undefined' ? window.location.hostname.toLowerCase() : '';
    if (
      parsed.host === host &&
      (parsed.mode === 'lan' || parsed.mode === 'remote')
    ) {
      return parsed.mode;
    }
    sessionStorage.removeItem(MODE_OVERRIDE_KEY);
    return null;
  } catch {
    return null;
  }
}

export function saveModeOverride(mode: NetworkMode | null): void {
  try {
    if (mode === null) {
      sessionStorage.removeItem(MODE_OVERRIDE_KEY);
    } else {
      const host = typeof window !== 'undefined' ? window.location.hostname.toLowerCase() : '';
      sessionStorage.setItem(MODE_OVERRIDE_KEY, JSON.stringify({ host, mode }));
    }
  } catch {
    // ignore storage errors
  }
}

export function resolveServiceUrl(item: ServiceItem, mode: NetworkMode): {
  url: string;
  usedMode: NetworkMode;
  isFallback: boolean;
} {
  const lan = item.url_lan?.trim();
  const remote = item.url_remote?.trim();

  if (mode === 'lan') {
    if (lan) return { url: lan, usedMode: 'lan', isFallback: false };
    return { url: remote || '#', usedMode: 'remote', isFallback: Boolean(remote) };
  }
  if (remote) return { url: remote, usedMode: 'remote', isFallback: false };
  return { url: lan || '#', usedMode: 'lan', isFallback: Boolean(lan) };
}

export function formatShortHost(rawUrl: string): string {
  try {
    const u = new URL(rawUrl);
    return u.host + (u.pathname !== '/' && u.pathname.length <= 16 ? u.pathname : '');
  } catch {
    return rawUrl;
  }
}
