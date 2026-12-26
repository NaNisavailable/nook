import { Suspense, lazy, useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { Container, Settings } from 'lucide-react';
import type {
  BookmarkGroup,
  BootstrapResponse,
  DockerContainer,
  DockerSnapshot,
  HostStats,
  KomariNodeEntry,
  KomariSnapshot,
  NetworkMode,
  ServiceGroup,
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

const EMPTY_KOMARI: Record<string, KomariNodeEntry> = {};
const EMPTY_CONTAINERS: DockerContainer[] = [];
const EMPTY_SERVICES: ServiceGroup[] = [];
const EMPTY_BOOKMARKS: BookmarkGroup[] = [];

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

function SidebarClock() {
  const { time, shortDate } = useClock();
  return (
    <div className="sidebar-brand">
      <div className="sidebar-clock mono">{time}</div>
      <div className="sidebar-date">{shortDate}</div>
    </div>
  );
}

function TopbarClock({ siteName }: { siteName: string }) {
  const { time, shortDate } = useClock();
  return (
    <div className="pill glass-surface time-pill">
      <img src="/nook-logo.webp" alt="Nook" width={22} height={22} decoding="async" className="brand-logo" />
      <span className="brand-name">{siteName}</span>
      <span className="host-pill-divider" />
      <span className="time-pill-clock mono">{time}</span>
      <span className="host-pill-divider time-pill-date-sep" />
      <span className="time-pill-date">{shortDate}</span>
    </div>
  );
}

function fmtPct(v: number | undefined, available: boolean | undefined): string {
  if (!available || v === undefined || !Number.isFinite(v)) return '--%';
  return `${Math.round(v)}%`;
}

function fmtHostTitle(host: HostStats | null, stale: boolean): string | undefined {
  if (stale) return '遥测连接中断，点击重试';
  if (!host?.available) return undefined;
  const parts: string[] = [];
  if (Number.isFinite(host.mem_total_gb) && host.mem_total_gb > 0) {
    parts.push(`内存 ${host.mem_used_gb.toFixed(1)} / ${host.mem_total_gb.toFixed(1)} GB`);
  }
  if (Number.isFinite(host.disk_total_gb) && host.disk_total_gb > 0) {
    const used = host.disk_used_gb >= 1024 ? `${(host.disk_used_gb / 1024).toFixed(2)} TB` : `${Math.round(host.disk_used_gb)} GB`;
    const total = host.disk_total_gb >= 1024 ? `${(host.disk_total_gb / 1024).toFixed(2)} TB` : `${Math.round(host.disk_total_gb)} GB`;
    parts.push(`磁盘 ${used} / ${total}`);
  }
  if (host.updated_at) parts.push(`更新 ${host.updated_at}`);
  return parts.length > 0 ? parts.join(' · ') : undefined;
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
  const [bootstrapError, setBootstrapError] = useState(false);

  const [hostStats, setHostStats] = useState<HostStats | null>(() =>
    typeof window !== 'undefined' ? window.__TELEMETRY__?.host ?? null : null
  );
  const [dockerSnap, setDockerSnap] = useState<DockerSnapshot | null>(() =>
    typeof window !== 'undefined' ? window.__TELEMETRY__?.docker ?? null : null
  );
  const [komariSnap, setKomariSnap] = useState<KomariSnapshot | null>(() =>
    typeof window !== 'undefined' ? window.__TELEMETRY__?.komari ?? null : null
  );
  const [telemetryStale, setTelemetryStale] = useState(false);

  const [theme, setTheme] = useState<ThemeId>(() =>
    normalizeTheme(document.documentElement.getAttribute('data-theme'))
  );
  const [manualMode, setManualMode] = useState<NetworkMode | null>(() => readModeOverride());
  const [prefs, setPrefs] = useState<UiPrefs>(() => readPrefs());
  const [collapsed, setCollapsed] = useState<CollapsedMap>(() => readCollapsed());
  const siteName = prefs.siteName.trim() || bootstrap?.config.title || 'Nook';
  useEffect(() => { document.title = siteName; }, [siteName]);

  const [dockerOpen, setDockerOpen] = useState(false);
  const [dockerInitialQuery, setDockerInitialQuery] = useState<string | undefined>(undefined);
  const [settingsOpen, setSettingsOpen] = useState(false);
  const [settingsMounted, setSettingsMounted] = useState(false);
  const [dockerMounted, setDockerMounted] = useState(false);
  const [searchStuck, setSearchStuck] = useState(false);

  const searchInputRef = useRef<HTMLInputElement | null>(null);
  const searchSentinelRef = useRef<HTMLDivElement | null>(null);
  const pollTelemetryRef = useRef<() => void>(() => {});
  const pollAbortRef = useRef<AbortController | null>(null);
  const configVersionRef = useRef<number>(
    typeof window !== 'undefined' ? window.__BOOTSTRAP__?.config_version ?? 0 : 0
  );
  const dockerOpenRef = useRef(false);
  const hostSigRef = useRef('');
  const dockerSigRef = useRef('');
  const komariSigRef = useRef('');
  const failCountRef = useRef(0);

  const applyTheme = useCallback((next: ThemeId) => {
    const normalized = normalizeTheme(next);
    setTheme(normalized);
    document.documentElement.setAttribute('data-theme', normalized);
    try {
      localStorage.setItem(THEME_STORAGE_KEY, normalized);
    } catch {
      // ignore
    }
  }, []);

  const updatePrefs = useCallback((next: UiPrefs) => {
    setPrefs(next);
    applyPrefsToDocument(next, bootstrap?.wallpaper_versions);
    savePrefs(next);
  }, [bootstrap?.wallpaper_versions]);

  const toggleCollapse = useCallback((key: string) => {
    setCollapsed((prev) => {
      const next = { ...prev, [key]: !prev[key] };
      saveCollapsed(next);
      return next;
    });
  }, []);

  const toggleBookmarksCollapse = useCallback(() => {
    toggleCollapse('__bookmarks__');
  }, [toggleCollapse]);

  const handleOpenDocker = useCallback((initialQuery?: string) => {
    setDockerInitialQuery(initialQuery);
    setDockerMounted(true);
    setDockerOpen(true);
  }, []);

  const handleCloseDocker = useCallback(() => {
    setDockerOpen(false);
  }, []);

  const jumpToSection = useCallback((id: string, groupKey?: string) => {
    if (groupKey) {
      setCollapsed((prev) => {
        if (!prev[groupKey]) return prev;
        const next = { ...prev, [groupKey]: false };
        saveCollapsed(next);
        return next;
      });
    }
    window.requestAnimationFrame(() => {
      document.getElementById(id)?.scrollIntoView({ behavior: 'smooth', block: 'start' });
    });
  }, []);

  // Sync custom wallpaper & display attributes on mount and when server wallpaper versions update
  useEffect(() => {
    applyPrefsToDocument(prefs, bootstrap?.wallpaper_versions);
  }, [prefs, bootstrap?.wallpaper_versions]);

  useEffect(() => {
    dockerOpenRef.current = dockerOpen;
    if (dockerOpen) {
      pollTelemetryRef.current();
    }
  }, [dockerOpen]);

  useEffect(() => {
    const el = searchSentinelRef.current;
    if (!el || typeof IntersectionObserver === 'undefined') return;
    const obs = new IntersectionObserver(
      ([entry]) => setSearchStuck(!entry.isIntersecting),
      { threshold: 0 }
    );
    obs.observe(el);
    return () => obs.disconnect();
  }, [theme]);

  // Load config + services + bookmarks (skip if already inlined by Go server)
  const loadBootstrap = useCallback(async () => {
    try {
      const res = await fetch('/api/bootstrap', { cache: 'no-store' });
      if (res.status === 401) { window.location.reload(); return; }
      if (!res.ok) {
        setBootstrapError(true);
        return;
      }
      const data = (await res.json()) as BootstrapResponse;
      configVersionRef.current = data.config_version;
      setBootstrap(data);
      setBootstrapError(false);
      if (!readPrefs().siteName.trim() && data.config.title) document.title = data.config.title;
      try {
        if (!localStorage.getItem(THEME_STORAGE_KEY) && data.config.default_theme) {
          applyTheme(normalizeTheme(data.config.default_theme));
        }
      } catch {
        // ignore
      }
    } catch {
      setBootstrapError(true);
    }
  }, [applyTheme]);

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
    void loadBootstrap();
  }, [applyTheme, loadBootstrap]);

  // Poll live telemetry with slice-level equality checks so unchanged slices
  // (e.g. Docker / Komari) never trigger unnecessary ServiceGrid/SearchBar re-renders.
  useEffect(() => {
    let active = true;
    const poll = async () => {
      pollAbortRef.current?.abort();
      const ctrl = new AbortController();
      pollAbortRef.current = ctrl;
      try {
        const url = dockerOpenRef.current ? '/api/telemetry?detail=1' : '/api/telemetry';
        const res = await fetch(url, { cache: 'no-store', signal: ctrl.signal });
        if (res.status === 401) { window.location.reload(); return; }
        if (!res.ok) {
          failCountRef.current += 1;
          if (active && failCountRef.current >= 2) setTelemetryStale(true);
          return;
        }
        const data = (await res.json()) as TelemetryResponse;
        if (!active || ctrl.signal.aborted) return;

        failCountRef.current = 0;
        setTelemetryStale((prev) => (prev ? false : prev));

        if (
          typeof data.config_version === 'number' &&
          configVersionRef.current > 0 &&
          data.config_version !== configVersionRef.current
        ) {
          void loadBootstrap();
        }

        const nextHostSig = JSON.stringify({ ...data.host, updated_at: '' });
        if (nextHostSig !== hostSigRef.current) {
          hostSigRef.current = nextHostSig;
          setHostStats(data.host);
        }

        const nextDockerSig = JSON.stringify({ ...data.docker, updated_at: '' });
        if (nextDockerSig !== dockerSigRef.current) {
          dockerSigRef.current = nextDockerSig;
          setDockerSnap(data.docker);
        }

        const nextKomariSig = JSON.stringify({ ...data.komari, updated_at: '' });
        if (nextKomariSig !== komariSigRef.current) {
          komariSigRef.current = nextKomariSig;
          setKomariSnap(data.komari);
        }
      } catch {
        if (ctrl.signal.aborted) return;
        failCountRef.current += 1;
        if (active && failCountRef.current >= 2) setTelemetryStale(true);
      }
    };
    pollTelemetryRef.current = poll;

    // Seed signatures from inline telemetry (without updated_at) so unchanged ticks skip re-renders.
    const seed = window.__TELEMETRY__;
    if (seed) {
      hostSigRef.current = JSON.stringify({ ...seed.host, updated_at: '' });
      dockerSigRef.current = JSON.stringify({ ...seed.docker, updated_at: '' });
      komariSigRef.current = JSON.stringify({ ...seed.komari, updated_at: '' });
    }
    const seedAge = seed?.generated_at_ms ? Date.now() - seed.generated_at_ms : Infinity;
    if (seedAge > 4500) {
      void poll();
    }

    const id = window.setInterval(() => {
      if (!document.hidden) void poll();
    }, 4000);
    const onVisible = () => {
      if (!document.hidden) void poll();
    };
    document.addEventListener('visibilitychange', onVisible);
    return () => {
      active = false;
      pollAbortRef.current?.abort();
      window.clearInterval(id);
      document.removeEventListener('visibilitychange', onVisible);
    };
  }, [loadBootstrap]);

  // Lock background scroll while the Docker drawer or settings popover is open.
  useEffect(() => {
    if (!dockerOpen && !settingsOpen) return;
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

  // Global keyboard shortcuts: Cmd/Ctrl+K, "/", or any printable key focuses search immediately.
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (dockerOpen || settingsOpen) return;

      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault();
        searchInputRef.current?.focus({ preventScroll: true });
        return;
      }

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
        searchInputRef.current?.focus({ preventScroll: true });
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [dockerOpen, settingsOpen]);

  const detectedMode = detectClientNetworkMode(bootstrap?.detected_mode);
  const activeMode: NetworkMode = manualMode ?? detectedMode;

  const setNetworkMode = useCallback((next: NetworkMode) => {
    if (next === detectedMode && manualMode !== null) {
      setManualMode(null);
      saveModeOverride(null);
    } else {
      setManualMode(next);
      saveModeOverride(next);
    }
  }, [detectedMode, manualMode]);

  const showDocker =
    (bootstrap?.config.docker.enabled ?? false) &&
    Boolean(dockerSnap?.available);
  const containers = showDocker ? dockerSnap?.containers ?? EMPTY_CONTAINERS : EMPTY_CONTAINERS;
  const containersByName = useMemo(() => {
    const map = new Map<string, DockerContainer>();
    for (const c of containers) {
      map.set(c.name.toLowerCase(), c);
    }
    return map;
  }, [containers]);

  const host = hostStats;
  const hostTitle = fmtHostTitle(host, telemetryStale);
  const hostDotClass = `status-dot${telemetryStale ? ' err' : host?.available ? '' : ' muted'}`;
  const hostLabel = bootstrap?.config.host.label || '主机状态';
  const openInNewTab = bootstrap?.config.search.open_in_new_tab ?? true;
  const defaultProvider = bootstrap?.config.search.default_provider ?? 'google';
  const suggestionsEnabled = bootstrap?.config.search.suggestions ?? true;
  const services = bootstrap?.services ?? EMPTY_SERVICES;
  const bookmarks = bootstrap?.bookmarks ?? EMPTY_BOOKMARKS;
  const komariNodes = komariSnap?.nodes ?? EMPTY_KOMARI;

  const dockerHasStopped = Boolean(dockerSnap?.available && dockerSnap.running < dockerSnap.total);
  const dockerDotClass = `status-dot${telemetryStale ? ' err' : dockerHasStopped ? ' warn' : dockerSnap?.available ? '' : ' muted'}`;

  const searchBarNode = (
    <SearchBar
      services={services}
      bookmarks={bookmarks}
      containers={containers}
      dockerStatsFresh={Boolean(dockerSnap?.stats_fresh)}
      mode={activeMode}
      defaultProvider={defaultProvider}
      openInNewTab={openInNewTab}
      suggestionsEnabled={suggestionsEnabled}
      onOpenDocker={handleOpenDocker}
      inputRef={searchInputRef}
    />
  );

  const categoryNavNode =
    services.length + (bookmarks.length > 0 ? 1 : 0) >= 2 ? (
      <nav className="category-nav" aria-label="快速跳转分类">
        {services.map((grp, idx) => (
          <button
            key={`${grp.name}-${idx}`}
            type="button"
            className="category-nav-pill"
            onClick={() => jumpToSection(`group-${idx}`, grp.name)}
          >
            <span>{grp.name}</span>
            <span className="category-nav-count">{grp.items.length}</span>
          </button>
        ))}
        {bookmarks.length > 0 && (
          <button
            type="button"
            className="category-nav-pill"
            onClick={() => jumpToSection('bookmarks-section', '__bookmarks__')}
          >
            <span>常用书签</span>
            <span className="category-nav-count">
              {bookmarks.reduce((s, g) => s + g.items.length, 0)}
            </span>
          </button>
        )}
      </nav>
    ) : null;

  const dockerBtnNode = (
    <button
      type="button"
      className="pill glass-surface"
      onClick={() => handleOpenDocker()}
      onMouseEnter={preloadDocker}
      onFocus={preloadDocker}
      title={
        telemetryStale
          ? '遥测连接中断'
          : dockerSnap?.available
            ? `运行中 ${dockerSnap.running} / 共 ${dockerSnap.total}`
            : undefined
      }
    >
      <span className={dockerDotClass} />
      <Container size={14} />
      <span>Docker</span>
      {dockerSnap?.available && (
        <span className="mono" style={{ color: 'var(--ink-1)' }}>
          {dockerHasStopped ? `${dockerSnap.running}/${dockerSnap.total}` : dockerSnap.running}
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
            wallpaperVersions={bootstrap?.wallpaper_versions}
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
        const pct = host?.available && Number.isFinite(num) ? Math.max(0, Math.min(100, num)) : 0;
        const level = pct >= 90 ? ' danger' : pct >= 75 ? ' warn' : '';
        return (
          <div key={label as string} className="desk-bar-row">
            <div className="desk-bar-label">
              <span>{label}</span>
              <span className="mono">{fmtPct(val as number | undefined, host?.available)}</span>
            </div>
            <div className="bar-track">
              <div
                className={`bar-fill${level}`}
                style={{ transform: `scaleX(${pct / 100})` }}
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
        {bootstrapError && !bootstrap ? (
          <div className="empty-state">
            <p>配置加载失败，请检查网络或服务状态。</p>
            <button type="button" className="container-action-btn" onClick={() => void loadBootstrap()}>
              重新加载
            </button>
          </div>
        ) : (
          <ServiceGrid
            groups={services}
            mode={activeMode}
            openInNewTab={openInNewTab}
            containersByName={containersByName}
            dockerStatsFresh={Boolean(dockerSnap?.stats_fresh)}
            komariNodes={komariNodes}
            collapsed={collapsed}
            onToggleCollapse={toggleCollapse}
          />
        )}
      </main>

      <BookmarksDock
        groups={bookmarks}
        openInNewTab={openInNewTab}
        collapsed={Boolean(collapsed['__bookmarks__'])}
        onToggleCollapse={toggleBookmarksCollapse}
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
            <SidebarClock />

            {prefs.showHostStats && (
              <div
                className="sidebar-block host-status-pill"
                title={hostTitle}
                role={telemetryStale ? 'button' : undefined}
                tabIndex={telemetryStale ? 0 : undefined}
                style={telemetryStale ? { cursor: 'pointer' } : undefined}
                onClick={telemetryStale ? () => pollTelemetryRef.current() : undefined}
                onKeyDown={telemetryStale ? (e) => {
                  if (e.key === 'Enter' || e.key === ' ') {
                    e.preventDefault();
                    pollTelemetryRef.current();
                  }
                } : undefined}
              >
                <div className="sidebar-block-title">
                  <span className={hostDotClass} />
                  <span>{hostLabel}</span>
                </div>
                {hostBarsNode}
              </div>
            )}

            <nav className="sidebar-nav" aria-label="分类导航">
              <div className="sidebar-block-title">分类目录</div>
              {services.map((grp, idx) => (
                <a
                  key={`${grp.name}-${idx}`}
                  href={`#group-${idx}`}
                  className="sidebar-nav-item"
                  onClick={(e) => {
                    e.preventDefault();
                    jumpToSection(`group-${idx}`, grp.name);
                  }}
                >
                  <span>{grp.name}</span>
                  <span className="section-count">{grp.items.length}</span>
                </a>
              ))}
              {bookmarks.length > 0 && (
                <a
                  href="#bookmarks-section"
                  className="sidebar-nav-item"
                  onClick={(e) => {
                    e.preventDefault();
                    jumpToSection('bookmarks-section', '__bookmarks__');
                  }}
                >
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
                  <img src="/nook-logo.webp" alt="Nook" width={22} height={22} decoding="async" className="brand-logo" />
                  <span>{siteName}</span>
                </span>
              </div>
              {topbarRightNode}
            </header>

            <div ref={searchSentinelRef} className="search-sentinel" aria-hidden="true" />
            <div className={`search-row${searchStuck ? ' is-stuck' : ''}`}>{searchBarNode}{categoryNavNode}</div>
            {mainContentNode}
          </div>
        </div>
      ) : (
        <div className="app-shell">
          <header className="topbar">
            <div className="topbar-left">
              <TopbarClock siteName={siteName} />

              {theme !== 'desk' && prefs.showHostStats && (
                <div
                  className="pill glass-surface host-status-pill"
                  title={hostTitle}
                  role={telemetryStale ? 'button' : undefined}
                  tabIndex={telemetryStale ? 0 : undefined}
                  style={telemetryStale ? { cursor: 'pointer' } : undefined}
                  onClick={telemetryStale ? () => pollTelemetryRef.current() : undefined}
                  onKeyDown={telemetryStale ? (e) => {
                    if (e.key === 'Enter' || e.key === ' ') {
                      e.preventDefault();
                      pollTelemetryRef.current();
                    }
                  } : undefined}
                >
                  <span className={hostDotClass} />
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
            <div
              className="desk-host-strip glass-surface host-status-pill"
              title={hostTitle}
              role={telemetryStale ? 'button' : undefined}
              tabIndex={telemetryStale ? 0 : undefined}
              style={telemetryStale ? { cursor: 'pointer' } : undefined}
              onClick={telemetryStale ? () => pollTelemetryRef.current() : undefined}
              onKeyDown={telemetryStale ? (e) => {
                if (e.key === 'Enter' || e.key === ' ') {
                  e.preventDefault();
                  pollTelemetryRef.current();
                }
              } : undefined}
            >
              <span className="desk-host-strip-label">
                <span className={hostDotClass} />
                <span>{hostLabel}</span>
              </span>
              {[
                ['CPU', host?.cpu_pct],
                ['内存', host?.mem_pct],
                ['磁盘', host?.disk_pct],
              ].map(([label, val]) => {
                const num = typeof val === 'number' ? val : 0;
                const pct = host?.available && Number.isFinite(num) ? Math.max(0, Math.min(100, num)) : 0;
                const level = pct >= 90 ? ' danger' : pct >= 75 ? ' warn' : '';
                return (
                  <div key={label as string} className="desk-bar-row">
                    <div className="desk-bar-label">
                      <span>{label}</span>
                      <span className="mono">{fmtPct(val as number | undefined, host?.available)}</span>
                    </div>
                    <div className="bar-track">
                      <div
                        className={`bar-fill${level}`}
                        style={{ transform: `scaleX(${pct / 100})` }}
                      />
                    </div>
                  </div>
                );
              })}
            </div>
          )}

          <div ref={searchSentinelRef} className="search-sentinel" aria-hidden="true" />
          <div className={`search-row${searchStuck ? ' is-stuck' : ''}`}>{searchBarNode}{categoryNavNode}</div>

          {mainContentNode}
        </div>
      )}

      {showDocker && dockerMounted && (
        <Suspense fallback={null}>
          <DockerDrawer
            open={dockerOpen}
            onClose={handleCloseDocker}
            docker={dockerSnap ?? undefined}
            initialQuery={dockerInitialQuery}
            onRefresh={() => pollTelemetryRef.current()}
          />
        </Suspense>
      )}
    </>
  );
}
export default App;
