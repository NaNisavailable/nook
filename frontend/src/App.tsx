import { Suspense, lazy, useEffect, useMemo, useRef, useState } from 'react';
import { Container, Settings } from 'lucide-react';
import type {
  BootstrapResponse,
  DockerContainer,
  NetworkMode,
  TelemetryResponse,
  ThemeId,
} from './types';
import { THEME_STORAGE_KEY, normalizeTheme } from './lib/themes';
import {
  detectClientNetworkMode,
  readModeOverride,
  saveModeOverride,
} from './lib/network';
import {
  applyPrefsToDocument,
  readCollapsed,
  readPrefs,
  saveCollapsed,
  savePrefs,
  type CollapsedMap,
  type UiPrefs,
} from './lib/prefs';
import { SearchBar } from './components/SearchBar';
import { ServiceGrid } from './components/ServiceGrid';
import { BookmarksDock } from './components/BookmarksDock';

const SettingsPopover = lazy(() =>
  import('./components/SettingsPopover').then((m) => ({ default: m.SettingsPopover }))
);
const DockerDrawer = lazy(() =>
  import('./components/DockerDrawer').then((m) => ({ default: m.DockerDrawer }))
);
const preloadSettings = () => { void import('./components/SettingsPopover'); };
const preloadDocker = () => { void import('./components/DockerDrawer'); };

function useClock() {
  const [now, setNow] = useState(() => new Date());
  useEffect(() => {
    // Only HH:MM is shown: tick on minute boundaries instead of every second.
    let interval = 0;
    const align = window.setTimeout(() => {
      setNow(new Date());
      interval = window.setInterval(() => setNow(new Date()), 60_000);
    }, 60_000 - (Date.now() % 60_000));
    return () => {
      window.clearTimeout(align);
      window.clearInterval(interval);
    };
  }, []);
  const hh = String(now.getHours()).padStart(2, '0');
  const mm = String(now.getMinutes()).padStart(2, '0');
  const weekday = ['周日', '周一', '周二', '周三', '周四', '周五', '周六'][
    now.getDay()
  ];
  const shortDate = `${now.getMonth() + 1}月${now.getDate()}日 ${weekday}`;
  return { time: `${hh}:${mm}`, shortDate };
}

function fmtPct(v: number | undefined, available: boolean | undefined): string {
  if (!available || v === undefined || !Number.isFinite(v)) return '--%';
  return `${Math.round(v)}%`;
}

declare global {
  interface Window {
    __BOOTSTRAP__?: BootstrapResponse;
    __TELEMETRY__?: TelemetryResponse;
  }
}

export function App() {
  const [bootstrap, setBootstrap] = useState<BootstrapResponse | null>(() =>
    typeof window !== 'undefined' ? window.__BOOTSTRAP__ ?? null : null
  );
  const [telemetry, setTelemetry] = useState<TelemetryResponse | null>(() =>
    typeof window !== 'undefined' ? window.__TELEMETRY__ ?? null : null
  );
  const [theme, setTheme] = useState<ThemeId>(() =>
    normalizeTheme(document.documentElement.getAttribute('data-theme'))
  );
  const [manualMode, setManualMode] = useState<NetworkMode | null>(() => readModeOverride());
  const [prefs, setPrefs] = useState<UiPrefs>(() => readPrefs());
  const [collapsed, setCollapsed] = useState<CollapsedMap>(() => readCollapsed());
  const siteName = prefs.siteName.trim() || bootstrap?.config.title || 'Nook';
  useEffect(() => { document.title = siteName; }, [siteName]);
  const [dockerOpen, setDockerOpen] = useState(false);
  const [settingsOpen, setSettingsOpen] = useState(false);
  const [settingsMounted, setSettingsMounted] = useState(false);
  const [dockerMounted, setDockerMounted] = useState(false);
  const [searchQuery, setSearchQuery] = useState('');
  const searchInputRef = useRef<HTMLInputElement | null>(null);
  const pollTelemetryRef = useRef<() => void>(() => {});
  const { time, shortDate } = useClock();

  const applyTheme = (next: ThemeId) => {
    const normalized = normalizeTheme(next);
    setTheme(normalized);
    document.documentElement.setAttribute('data-theme', normalized);
    try {
      localStorage.setItem(THEME_STORAGE_KEY, normalized);
    } catch {
      // ignore
    }
  };

  const updatePrefs = (next: UiPrefs) => {
    setPrefs(next);
    applyPrefsToDocument(next);
    savePrefs(next);
  };

  const toggleCollapse = (key: string) => {
    setCollapsed((prev) => {
      const next = { ...prev, [key]: !prev[key] };
      saveCollapsed(next);
      return next;
    });
  };

  // Sync custom wallpaper & display attributes on mount
  useEffect(() => {
    applyPrefsToDocument(prefs);
  }, []);

  // Load config + services + bookmarks (skip if already inlined by Go server)
  useEffect(() => {
    const initial = window.__BOOTSTRAP__;
    if (initial) {
      if (!readPrefs().siteName.trim() && initial.config.title) document.title = initial.config.title;
      try {
        if (!localStorage.getItem(THEME_STORAGE_KEY) && initial.config.default_theme) {
          applyTheme(normalizeTheme(initial.config.default_theme));
        }
      } catch {
        // ignore
      }
      return;
    }

    let active = true;
    const load = async () => {
      try {
        const res = await fetch('/api/bootstrap', { cache: 'no-store' });
        if (!res.ok) return;
        const data = (await res.json()) as BootstrapResponse;
        if (!active) return;
        setBootstrap(data);
        if (!readPrefs().siteName.trim() && data.config.title) document.title = data.config.title;
        try {
          if (!localStorage.getItem(THEME_STORAGE_KEY) && data.config.default_theme) {
            applyTheme(normalizeTheme(data.config.default_theme));
          }
        } catch {
          // ignore
        }
      } catch {
        // ignore transient error
      }
    };
    load();
    return () => {
      active = false;
    };
  }, []);

  // Poll live telemetry (host + docker + komari). Inlined telemetry is only
  // first-paint seed data (it may come from a 304-cached HTML), so always
  // refetch immediately on load.
  useEffect(() => {
    let active = true;
    const poll = async () => {
      try {
        const res = await fetch('/api/telemetry', { cache: 'no-store' });
        if (res.status === 401) { window.location.reload(); return; }
        if (!res.ok) return;
        const data = (await res.json()) as TelemetryResponse;
        if (active) setTelemetry(data);
      } catch {
        // ignore
      }
    };
    pollTelemetryRef.current = poll;
    poll();
    const id = window.setInterval(() => {
      if (!document.hidden) poll();
    }, 4000);
    const onVisible = () => {
      if (!document.hidden) poll();
    };
    document.addEventListener('visibilitychange', onVisible);
    return () => {
      active = false;
      window.clearInterval(id);
      document.removeEventListener('visibilitychange', onVisible);
    };
  }, []);

  // Lock background scroll while the Docker drawer or settings popover is
  // open, so only the overlay itself scrolls.
  useEffect(() => {
    if (!dockerOpen && !settingsOpen) return;
    // Lock both <html> and <body>: html carries overflow-x: clip (for the
    // sticky search bar), which stops body's overflow from propagating to
    // the viewport, so locking body alone no longer stops page scroll.
    const root = document.documentElement;
    const prevRoot = root.style.overflow;
    const prevBody = document.body.style.overflow;
    root.style.overflow = 'hidden';
    document.body.style.overflow = 'hidden';
    return () => {
      root.style.overflow = prevRoot;
      document.body.style.overflow = prevBody;
    };
  }, [dockerOpen, settingsOpen]);

  // Global keyboard shortcuts: "/" or any printable key focuses search immediately
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (dockerOpen || settingsOpen) return;

      const active = document.activeElement as HTMLElement | null;
      const tag = (active?.tagName || '').toUpperCase();
      if (
        tag === 'INPUT' ||
        tag === 'TEXTAREA' ||
        tag === 'SELECT' ||
        active?.isContentEditable
      ) {
        return;
      }

      if (e.metaKey || e.ctrlKey || e.altKey) return;

      if (e.key === '/') {
        e.preventDefault();
        searchInputRef.current?.focus({ preventScroll: true });
        return;
      }

      if (e.isComposing || e.key === 'Process' || (e.key.length === 1 && e.key !== ' ')) {
        // Focus synchronously without preventDefault so the browser inserts the
        // first keystroke (and handles IME composition) natively once.
        searchInputRef.current?.focus({ preventScroll: true });
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [dockerOpen, settingsOpen]);

  const detectedMode = detectClientNetworkMode(bootstrap?.detected_mode);
  const activeMode: NetworkMode = manualMode ?? detectedMode;

  const setNetworkMode = (next: NetworkMode) => {
    if (next === detectedMode && manualMode !== null) {
      setManualMode(null);
      saveModeOverride(null);
    } else {
      setManualMode(next);
      saveModeOverride(next);
    }
  };

  const showDocker =
    (bootstrap?.config.docker.enabled ?? false) &&
    Boolean(telemetry?.docker?.available);
  const containers = showDocker ? telemetry?.docker?.containers ?? [] : [];
  const containersByName = useMemo(() => {
    const map = new Map<string, DockerContainer>();
    for (const c of containers) {
      map.set(c.name.toLowerCase(), c);
    }
    return map;
  }, [containers]);

  const host = telemetry?.host;
  const hostLabel = bootstrap?.config.host.label || '群晖状态';
  const openInNewTab = bootstrap?.config.search.open_in_new_tab ?? true;
  const defaultProvider = bootstrap?.config.search.default_provider ?? 'google';
  const suggestionsEnabled = bootstrap?.config.search.suggestions ?? true;
  const services = bootstrap?.services ?? [];
  const bookmarks = bootstrap?.bookmarks ?? [];

  const searchBarNode = (
    <SearchBar
      services={services}
      bookmarks={bookmarks}
      containers={containers}
      mode={activeMode}
      defaultProvider={defaultProvider}
      openInNewTab={openInNewTab}
      suggestionsEnabled={suggestionsEnabled}
      query={searchQuery}
      onQueryChange={setSearchQuery}
      onOpenDocker={() => { setDockerMounted(true); setDockerOpen(true); }}
      inputRef={searchInputRef}
    />
  );

  const dockerBtnNode = (
    <button
      type="button"
      className="pill glass-surface"
      onClick={() => { setDockerMounted(true); setDockerOpen(true); }}
      onMouseEnter={preloadDocker}
      onFocus={preloadDocker}
    >
      <span
        className={`status-dot${telemetry?.docker?.available ? '' : ' muted'}`}
      />
      <Container size={14} />
      <span>Docker</span>
      {telemetry?.docker?.available && (
        <span className="mono" style={{ color: 'var(--ink-1)' }}>
          {telemetry.docker.running}
        </span>
      )}
    </button>
  );

  const topbarRightNode = (
    <div className="topbar-right">
      {showDocker && dockerBtnNode}
      {settingsMounted ? (
        <Suspense
          fallback={
            <button type="button" className="pill glass-surface" aria-expanded={settingsOpen} aria-haspopup="dialog">
              <Settings size={15} />
              <span>设置</span>
            </button>
          }
        >
          <SettingsPopover
            open={settingsOpen}
            onOpenChange={setSettingsOpen}
            theme={theme}
            onThemeChange={applyTheme}
            prefs={prefs}
            onPrefsChange={updatePrefs}
            networkMode={activeMode}
            detectedMode={detectedMode}
            isManualMode={manualMode !== null}
            onNetworkModeChange={setNetworkMode}
            authEnabled={bootstrap?.auth_enabled}
          />
        </Suspense>
      ) : (
        <button
          type="button"
          className="pill glass-surface"
          aria-expanded={false}
          aria-haspopup="dialog"
          onMouseEnter={preloadSettings}
          onFocus={preloadSettings}
          onClick={() => { setSettingsMounted(true); setSettingsOpen(true); }}
        >
          <Settings size={15} />
          <span>设置</span>
        </button>
      )}
    </div>
  );

  const hostBarsNode = (
    <div className="desk-bars">
      {[
        ['CPU', host?.cpu_pct],
        ['内存', host?.mem_pct],
        ['磁盘', host?.disk_pct],
      ].map(([label, val]) => {
        const num = typeof val === 'number' ? val : 0;
        return (
          <div key={label as string} className="desk-bar-row">
            <div className="desk-bar-label">
              <span>{label}</span>
              <span className="mono">{fmtPct(val as number | undefined, host?.available)}</span>
            </div>
            <div className="bar-track">
              <div
                className={`bar-fill${num >= 80 ? ' warn' : ''}`}
                style={{ transform: `scaleX(${(host?.available ? Math.min(100, num) : 0) / 100})` }}
              />
            </div>
          </div>
        );
      })}
    </div>
  );

  const mainContentNode = (
    <>
      <main>
        <ServiceGrid
          groups={services}
          mode={activeMode}
          openInNewTab={openInNewTab}
          containersByName={containersByName}
          komariNodes={telemetry?.komari?.nodes ?? {}}
          collapsed={collapsed}
          onToggleCollapse={toggleCollapse}
        />
      </main>

      <BookmarksDock
        groups={bookmarks}
        openInNewTab={openInNewTab}
        collapsed={Boolean(collapsed['__bookmarks__'])}
        onToggleCollapse={() => toggleCollapse('__bookmarks__')}
      />
    </>
  );

  return (
    <>
      <div className="wallpaper-layer" aria-hidden="true" />
      <div className="wallpaper-scrim" aria-hidden="true" />

      {theme === 'sidebar' ? (
        <div className="app-shell sidebar-shell">
          <aside className="app-sidebar glass-surface" aria-label="导航侧栏">
            <div className="sidebar-brand">
              <div className="sidebar-clock mono">{time}</div>
              <div className="sidebar-date">{shortDate}</div>
            </div>

            {prefs.showHostStats && (
              <div className="sidebar-block host-status-pill">
                <div className="sidebar-block-title">
                  <span className={`status-dot${host?.available ? '' : ' muted'}`} />
                  <span>{hostLabel}</span>
                </div>
                {hostBarsNode}
              </div>
            )}

            <nav className="sidebar-nav" aria-label="分类导航">
              <div className="sidebar-block-title">分类目录</div>
              {services.map((grp, idx) => (
                <a key={grp.name} href={`#group-${idx}`} className="sidebar-nav-item">
                  <span>{grp.name}</span>
                  <span className="section-count">{grp.items.length}</span>
                </a>
              ))}
              {bookmarks.length > 0 && (
                <a href="#bookmarks-section" className="sidebar-nav-item">
                  <span>常用书签</span>
                  <span className="section-count">
                    {bookmarks.reduce((s, g) => s + g.items.length, 0)}
                  </span>
                </a>
              )}
            </nav>
          </aside>

          <div className="sidebar-main">
            <header className="topbar">
              <div className="topbar-left">
                <span className="sidebar-page-title">
                  <img src="/nook-logo.webp" alt="Nook" className="brand-logo" />
                  <span>{siteName}</span>
                </span>
              </div>
              {topbarRightNode}
            </header>

            <div className="search-row">{searchBarNode}</div>
            {mainContentNode}
          </div>
        </div>
      ) : (
        <div className="app-shell">
          <header className="topbar">
            <div className="topbar-left">
              <div className="pill glass-surface time-pill">
                <img src="/nook-logo.webp" alt="Nook" className="brand-logo" />
                <span className="brand-name">{siteName}</span>
                <span className="host-pill-divider" />
                <span className="time-pill-clock mono">{time}</span>
                <span className="host-pill-divider" />
                <span>{shortDate}</span>
              </div>

              {theme !== 'desk' && prefs.showHostStats && (
                <div className="pill glass-surface host-status-pill">
                  <span className={`status-dot${host?.available ? '' : ' muted'}`} />
                  <span>{hostLabel}</span>
                  <span className="host-pill-divider" />
                  <span className="host-pill-stats mono">
                    <span>
                      CPU<span className="host-metric-val">{fmtPct(host?.cpu_pct, host?.available)}</span>
                    </span>
                    <span>
                      内存<span className="host-metric-val">{fmtPct(host?.mem_pct, host?.available)}</span>
                    </span>
                    <span>
                      磁盘<span className="host-metric-val">{fmtPct(host?.disk_pct, host?.available)}</span>
                    </span>
                  </span>
                </div>
              )}
            </div>

            {topbarRightNode}
          </header>

          {theme === 'desk' && prefs.showHostStats && (
            <div className="desk-host-strip glass-surface host-status-pill">
              <span className="desk-host-strip-label">
                <span className={`status-dot${host?.available ? '' : ' muted'}`} />
                <span>{hostLabel}</span>
              </span>
              {[
                ['CPU', host?.cpu_pct],
                ['内存', host?.mem_pct],
                ['磁盘', host?.disk_pct],
              ].map(([label, val]) => {
                const num = typeof val === 'number' ? val : 0;
                return (
                  <div key={label as string} className="desk-bar-row">
                    <div className="desk-bar-label">
                      <span>{label}</span>
                      <span className="mono">{fmtPct(val as number | undefined, host?.available)}</span>
                    </div>
                    <div className="bar-track">
                      <div
                        className={`bar-fill${num >= 80 ? ' warn' : ''}`}
                        style={{ transform: `scaleX(${(host?.available ? Math.min(100, num) : 0) / 100})` }}
                      />
                    </div>
                  </div>
                );
              })}
            </div>
          )}

          <div className="search-row">{searchBarNode}</div>

          {mainContentNode}
        </div>
      )}

      {showDocker && dockerMounted && (
        <Suspense fallback={null}>
          <DockerDrawer
            open={dockerOpen}
            onClose={() => setDockerOpen(false)}
            docker={telemetry?.docker}
            onRefresh={() => pollTelemetryRef.current()}
          />
        </Suspense>
      )}
    </>
  );
}
export default App;
