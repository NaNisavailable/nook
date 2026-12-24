import type { SearchProviderId } from '../types';

export interface SearchProvider {
  id: SearchProviderId;
  label: string;
  prefix: string;
  buildUrl: (query: string) => string;
}

export const SEARCH_PROVIDERS: SearchProvider[] = [
  {
    id: 'google',
    label: 'Google',
    prefix: '@g',
    buildUrl: (q) => `https://www.google.com/search?q=${encodeURIComponent(q)}`,
  },
  {
    id: 'bing',
    label: 'Bing',
    prefix: '@b',
    buildUrl: (q) => `https://www.bing.com/search?q=${encodeURIComponent(q)}`,
  },
  {
    id: 'duckduckgo',
    label: 'DuckDuckGo',
    prefix: '@ddg',
    buildUrl: (q) => `https://duckduckgo.com/?q=${encodeURIComponent(q)}`,
  },
  {
    id: 'baidu',
    label: '百度',
    prefix: '@bd',
    buildUrl: (q) => `https://www.baidu.com/s?wd=${encodeURIComponent(q)}`,
  },
  {
    id: 'github',
    label: 'GitHub',
    prefix: '@gh',
    buildUrl: (q) => `https://github.com/search?q=${encodeURIComponent(q)}`,
  },
];

export function getSearchProvider(id: SearchProviderId): SearchProvider {
  return SEARCH_PROVIDERS.find((p) => p.id === id) ?? SEARCH_PROVIDERS[0];
}

export function parsePrefixQuery(raw: string, fallback: SearchProviderId): {
  provider: SearchProvider;
  query: string;
  hasPrefix: boolean;
} {
  const trimmed = raw.trimStart();
  for (const p of SEARCH_PROVIDERS) {
    if (trimmed.toLowerCase().startsWith(p.prefix + ' ')) {
      return {
        provider: p,
        query: trimmed.slice(p.prefix.length + 1).trim(),
        hasPrefix: true,
      };
    }
  }
  return {
    provider: getSearchProvider(fallback),
    query: raw.trim(),
    hasPrefix: false,
  };
}

export function parseDirectUrl(raw: string): string | null {
  const q = raw.trim();
  if (!q || /\s/.test(q)) return null;

  if (/^https?:\/\//i.test(q)) {
    try {
      const u = new URL(q);
      return u.toString();
    } catch {
      return null;
    }
  }

  // IPv4 with optional port/path (e.g. 192.168.1.1, 192.168.1.10:8096/web)
  if (/^\d{1,3}(\.\d{1,3}){3}(:\d+)?(\/.*)?$/.test(q)) {
    return `http://${q}`;
  }

  // localhost or *.nas / *.local with optional port/path
  if (/^(localhost|[a-z0-9-]+(\.[a-z0-9-]+)*\.(nas|local))(:\d+)?(\/.*)?$/i.test(q)) {
    return `http://${q}`;
  }

  // Domain with TLD (e.g. github.com, monitor.example.com/path)
  if (/^[a-z0-9-]+(\.[a-z0-9-]+)*\.[a-z]{2,}(:\d+)?(\/.*)?$/i.test(q)) {
    return `https://${q}`;
  }

  return null;
}
