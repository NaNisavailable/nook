import { memo, useEffect, useMemo, useRef, useState } from 'react';
import {
  Bookmark,
  ChevronDown,
  Container,
  ExternalLink,
  Globe,
  Search,
  X,
} from 'lucide-react';
import type {
  BookmarkGroup,
  DockerContainer,
  NetworkMode,
  SearchProviderId,
  ServiceGroup,
} from '../types';
import { formatDockerState, formatDockerStatus } from '../lib/dockerFormat';
import {
  SEARCH_PROVIDERS,
  getSearchProvider,
  parseDirectUrl,
  parsePrefixQuery,
  rankMatch,
} from '../lib/search';
import { resolveServiceUrl } from '../lib/network';

interface UnifiedResult {
  key: string;
  group: 'direct' | 'service' | 'bookmark' | 'docker' | 'suggest' | 'web';
  title: string;
  subtitle?: string;
  badge?: string;
  icon?: string;
  state?: string;
  action: () => void;
}

interface SearchBarProps {
  services: ServiceGroup[];
  bookmarks: BookmarkGroup[];
  containers: DockerContainer[];
  dockerStatsFresh?: boolean;
  mode: NetworkMode;
  defaultProvider: SearchProviderId;
  openInNewTab: boolean;
  suggestionsEnabled: boolean;
  query: string;
  onQueryChange: (value: string) => void;
  onOpenDocker: (initialQuery?: string) => void;
  inputRef: React.RefObject<HTMLInputElement | null>;
}

const PROVIDER_STORAGE_KEY = 'nook-search-provider';
const VALID_PROVIDERS = new Set<SearchProviderId>(['google', 'bing', 'duckduckgo', 'baidu', 'github']);

function readSavedProvider(fallback: SearchProviderId): SearchProviderId {
  try {
    const saved = localStorage.getItem(PROVIDER_STORAGE_KEY) as SearchProviderId | null;
    if (saved && VALID_PROVIDERS.has(saved)) return saved;
  } catch {
    // ignore
  }
  return fallback;
}

const GROUP_LABELS: Record<UnifiedResult['group'], string> = {
  direct: '直达网址',
  service: '服务与书签',
  bookmark: '服务与书签',
  docker: 'Docker 容器',
  suggest: '搜索建议',
  web: '网页搜索',
};

export const SearchBar = memo(function SearchBar({
  services,
  bookmarks,
  containers,
  dockerStatsFresh,
  mode,
  defaultProvider,
  openInNewTab,
  suggestionsEnabled,
  query,
  onQueryChange,
  onOpenDocker,
  inputRef,
}: SearchBarProps) {
  const [providerId, setProviderId] = useState<SearchProviderId>(() => readSavedProvider(defaultProvider));
  const [focused, setFocused] = useState(false);
  const [engineOpen, setEngineOpen] = useState(false);
  const [activeIdx, setActiveIdx] = useState(0);
  const [suggestions, setSuggestions] = useState<string[]>([]);
  const wrapRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    setProviderId((prev) => readSavedProvider(defaultProvider) || prev);
  }, [defaultProvider]);

  useEffect(() => {
    const onPointerDown = (e: PointerEvent) => {
      if (!wrapRef.current?.contains(e.target as Node)) {
        setFocused(false);
        setEngineOpen(false);
      }
    };
    window.addEventListener('pointerdown', onPointerDown);
    return () => window.removeEventListener('pointerdown', onPointerDown);
  }, []);

  const parsed = useMemo(() => parsePrefixQuery(query, providerId), [query, providerId]);

  useEffect(() => {
    if (!suggestionsEnabled || !focused || parsed.query.length < 2 || parseDirectUrl(parsed.query)) {
      setSuggestions([]);
      return;
    }
    const ctrl = new AbortController();
    const timer = window.setTimeout(async () => {
      try {
        const res = await fetch(
          `/api/suggest?q=${encodeURIComponent(parsed.query)}&provider=${encodeURIComponent(parsed.provider.id)}`,
          { signal: ctrl.signal }
        );
        if (!res.ok) return;
        const data = (await res.json()) as { suggestions?: string[] };
        setSuggestions(data.suggestions ?? []);
      } catch {
        // ignore abort/network error
      }
    }, 180);
    return () => {
      window.clearTimeout(timer);
      ctrl.abort();
    };
  }, [parsed.query, parsed.provider.id, suggestionsEnabled, focused]);

  const navigate = (url: string) => {
    if (openInNewTab) {
      window.open(url, '_blank', 'noopener,noreferrer');
    } else {
      window.location.href = url;
    }
    onQueryChange('');
    setFocused(false);
    inputRef.current?.blur();
  };

  const results = useMemo<UnifiedResult[]>(() => {
    const q = parsed.query.trim().toLowerCase();
    if (!q) return [];
    const list: UnifiedResult[] = [];

    const directUrl = parseDirectUrl(parsed.query);
    if (directUrl) {
      list.push({
        key: 'direct',
        group: 'direct',
        title: `打开 ${directUrl}`,
        subtitle: '检测到网址或 IP，回车直达',
        badge: 'URL',
        action: () => navigate(directUrl),
      });
    }

    // Services and bookmarks share one ranked list so an exact name match
    // (e.g. "x" -> X) always beats a loose description/URL match.
    const local: { rank: number; order: number; result: UnifiedResult }[] = [];
    let order = 0;
    for (const grp of services) {
      for (const item of grp.items) {
        const rank = rankMatch(item.name, `${item.description ?? ''} ${grp.name} ${item.url_lan ?? ''} ${item.url_remote ?? ''}`, q);
        if (rank >= 0) {
          const resolved = resolveServiceUrl(item, mode);
          local.push({
            rank, order: order++,
            result: {
              key: `svc-${grp.name}-${item.name}`,
              group: 'service',
              title: item.name,
              subtitle: item.description || grp.name,
              badge: resolved.usedMode === 'lan' ? '局域网' : '远程',
              icon: item.icon,
              action: () => navigate(resolved.url),
            },
          });
        }
      }
    }
    for (const grp of bookmarks) {
      for (const item of grp.items) {
        const rank = rankMatch(item.name, `${grp.name} ${item.url}`, q);
        if (rank >= 0) {
          local.push({
            rank, order: order++,
            result: {
              key: `bm-${grp.name}-${item.name}`,
              group: 'bookmark',
              title: item.name,
              subtitle: item.url,
              badge: grp.name,
              icon: item.icon,
              action: () => navigate(item.url),
            },
          });
        }
      }
    }
    local.sort((a, b) => a.rank - b.rank || a.order - b.order);
    list.push(...local.slice(0, 6).map((e) => e.result));

    const docker: { rank: number; order: number; result: UnifiedResult }[] = [];
    containers.forEach((c, i) => {
      const rank = rankMatch(c.name, c.image, q);
      if (rank >= 0) {
        docker.push({
          rank, order: i,
          result: {
            key: `dk-${c.id}`,
            group: 'docker',
            title: c.name,
            subtitle: `${formatDockerStatus(c.status)} · ${c.image}`,
            badge: c.state === 'running'
              ? (dockerStatsFresh && Number.isFinite(c.cpu_pct) ? `${c.cpu_pct.toFixed(1)}%` : '运行中')
              : formatDockerState(c.state),
            state: c.state,
            action: () => {
              onQueryChange('');
              setFocused(false);
              inputRef.current?.blur();
              onOpenDocker(c.name);
            },
          },
        });
      }
    });
    docker.sort((a, b) => a.rank - b.rank || a.order - b.order);
    list.push(...docker.slice(0, 3).map((e) => e.result));

    for (const s of suggestions.slice(0, 3)) {
      if (s.toLowerCase() !== q) {
        list.push({
          key: `sg-${s}`,
          group: 'suggest',
          title: s,
          subtitle: `在 ${parsed.provider.label} 中搜索`,
          action: () => navigate(parsed.provider.buildUrl(s)),
        });
      }
    }

    list.push({
      key: 'web-fallback',
      group: 'web',
      title: `用 ${parsed.provider.label} 搜索 "${parsed.query}"`,
      badge: parsed.provider.prefix,
      action: () => navigate(parsed.provider.buildUrl(parsed.query)),
    });

    return list;
  }, [parsed, services, bookmarks, containers, dockerStatsFresh, suggestions, mode, openInNewTab, onOpenDocker, onQueryChange, inputRef]);

  useEffect(() => {
    setActiveIdx(0);
  }, [query]);

  const currentProvider = getSearchProvider(providerId);
  const showDropdown = focused && query.trim().length > 0 && results.length > 0;

  let lastGroup: UnifiedResult['group'] | null = null;

  return (
    <div ref={wrapRef} className="search-bar-wrap">
      <div className="search-bar">
        <div style={{ position: 'relative' }}>
          <button
            type="button"
            className="engine-btn"
            onClick={() => setEngineOpen((v) => !v)}
            aria-label="切换搜索引擎"
            aria-expanded={engineOpen}
            aria-haspopup="menu"
          >
            <span>{parsed.hasPrefix ? parsed.provider.label : currentProvider.label}</span>
            <ChevronDown size={13} />
          </button>

          <div
            className={`engine-popover${engineOpen ? ' open' : ''}`}
            role="menu"
            aria-hidden={!engineOpen}
          >
            {SEARCH_PROVIDERS.map((p) => (
              <button
                key={p.id}
                type="button"
                role="menuitem"
                className={`result-item${p.id === providerId ? ' active' : ''}`}
                onClick={() => {
                  setProviderId(p.id);
                  try {
                    localStorage.setItem(PROVIDER_STORAGE_KEY, p.id);
                  } catch {
                    // ignore
                  }
                  setEngineOpen(false);
                  inputRef.current?.focus({ preventScroll: true });
                }}
              >
                <Globe size={14} />
                <span className="result-title" style={{ flex: 1 }}>
                  {p.label}
                </span>
                <span className="result-badge">{p.prefix}</span>
              </button>
            ))}
          </div>
        </div>

        <Search size={15} className="search-lead-icon" aria-hidden="true" />

        <input
          ref={inputRef}
          type="text"
          className="search-input"
          role="combobox"
          aria-expanded={showDropdown}
          aria-controls="nook-search-listbox"
          aria-activedescendant={showDropdown && results[activeIdx] ? `search-opt-${activeIdx}` : undefined}
          aria-autocomplete="list"
          value={query}
          onFocus={() => setFocused(true)}
          onChange={(e) => onQueryChange(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'ArrowDown') {
              e.preventDefault();
              setActiveIdx((i) => Math.min(i + 1, results.length - 1));
            } else if (e.key === 'ArrowUp') {
              e.preventDefault();
              setActiveIdx((i) => Math.max(i - 1, 0));
            } else if (e.key === 'Escape') {
              setFocused(false);
              inputRef.current?.blur();
            } else if (e.key === 'Enter') {
              e.preventDefault();
              const chosen = results[activeIdx] ?? results[0];
              if (chosen) chosen.action();
            }
          }}
          placeholder="搜索服务、书签或网址..."
          aria-label="搜索"
          autoComplete="off"
          spellCheck={false}
        />

        {query.length > 0 ? (
          <button
            type="button"
            className="search-clear-btn"
            aria-label="清除搜索"
            onClick={() => {
              onQueryChange('');
              inputRef.current?.focus({ preventScroll: true });
            }}
          >
            <X size={14} />
          </button>
        ) : (
          <kbd className="search-kbd" aria-hidden="true">/</kbd>
        )}
      </div>

      {showDropdown && (
        <div id="nook-search-listbox" className="search-dropdown" role="listbox">
          {results.map((r, idx) => {
            const headerKey = r.group === 'bookmark' ? 'service' : r.group;
            const showHeader = headerKey !== lastGroup;
            lastGroup = headerKey;
            return (
              <div key={r.key} role="presentation">
                {showHeader && (
                  <div className="result-group-label" role="presentation">{GROUP_LABELS[r.group]}</div>
                )}
                <button
                  id={`search-opt-${idx}`}
                  type="button"
                  role="option"
                  aria-selected={idx === activeIdx}
                  className={`result-item${idx === activeIdx ? ' active' : ''}`}
                  onMouseEnter={() => setActiveIdx(idx)}
                  onMouseDown={(e) => {
                    e.preventDefault();
                    r.action();
                  }}
                >
                  <span className="result-icon">
                    {r.icon ? (
                      <img
                        src={r.icon}
                        alt=""
                        width={20}
                        height={20}
                        decoding="async"
                        loading="lazy"
                        onError={(e) => {
                          (e.currentTarget as HTMLImageElement).style.display = 'none';
                        }}
                      />
                    ) : r.group === 'direct' ? (
                      <ExternalLink size={14} />
                    ) : r.group === 'bookmark' ? (
                      <Bookmark size={14} />
                    ) : r.group === 'docker' ? (
                      <Container size={14} />
                    ) : (
                      <Search size={14} />
                    )}
                  </span>
                  <span className="result-text">
                    <span className="result-title">{r.title}</span>
                    {r.subtitle && <span className="result-sub">{r.subtitle}</span>}
                  </span>
                  {r.badge && <span className="result-badge">{r.badge}</span>}
                </button>
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
});
