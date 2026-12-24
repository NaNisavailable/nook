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

// Rank a local item (service/bookmark/container) against a query.
// Lower is better; -1 means no match.
//   0 name exactly equals query        ("x" -> "X")
//   1 name starts with query           ("git" -> "GitHub")
//   2 a word in the name starts with it ("hub" -> "Git Hub")
//   3 name contains query              ("hub" -> "GitHub")
//   4 description/group/url contains it (only for queries of 2+ chars,
//     so a single letter does not match everything via its URL)
export function rankMatch(name: string, extra: string, query: string): number {
  const q = query.trim().toLowerCase();
  if (!q) return -1;
  const n = name.trim().toLowerCase();
  if (n === q) return 0;
  if (n.startsWith(q)) return 1;
  if (n.split(/[^a-z0-9\u4e00-\u9fff]+/).some((w) => w.startsWith(q))) return 2;
  if (n.includes(q)) return 3;
  if (q.length >= 2 && extra.toLowerCase().includes(q)) return 4;
  return -1;
}
