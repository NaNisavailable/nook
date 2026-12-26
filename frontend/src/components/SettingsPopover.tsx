import { memo, useEffect, useRef, useState } from 'react';
import { Check, Settings, X } from 'lucide-react';
import type { NetworkMode, ThemeId } from '../types';
import { resolveWallpaperUrl, type UiPrefs } from '../lib/prefs';
import { THEMES, WALLPAPER_PRESETS, type WireframeId } from '../lib/themes';


interface SettingsPopoverProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  theme: ThemeId;
  onThemeChange: (theme: ThemeId) => void;
  prefs: UiPrefs;
  onPrefsChange: (prefs: UiPrefs) => void;
  networkMode: NetworkMode;
  detectedMode: NetworkMode;
  isManualMode: boolean;
  onNetworkModeChange: (mode: NetworkMode) => void;
  authEnabled?: boolean;
  wallpaperVersions?: Record<string, string>;
}

function ThemeWireframe({ id }: { id: WireframeId }) {
  if (id === 'paper') {
    return (
      <div className="wf wf-paper" aria-hidden="true">
        <div className="wf-pp-top">
          <span className="wf-pp-clock" />
          <span className="wf-pp-search" />
        </div>
        <div className="wf-pp-cols">
          <div className="wf-pp-col">
            <span className="wf-pp-rule" />
            <span className="wf-pp-line" />
            <span className="wf-pp-line short" />
          </div>
          <div className="wf-pp-col">
            <span className="wf-pp-rule" />
            <span className="wf-pp-line" />
            <span className="wf-pp-line accent" />
          </div>
        </div>
      </div>
    );
  }
  if (id === 'industrial') {
    return (
      <div className="wf wf-industrial" aria-hidden="true">
        <div className="wf-ind-bar">
          <span className="wf-ind-dot" />
          <span className="wf-ind-groove" />
        </div>
        <div className="wf-ind-keys">
          <span />
          <span />
          <span />
          <span />
        </div>
      </div>
    );
  }
  if (id === 'sidebar') {
    return (
      <div className="wf wf-sidebar" aria-hidden="true">
        <div className="wf-sb-rail">
          <span className="wf-sb-clock" />
          <span className="wf-sb-nav active" />
          <span className="wf-sb-nav" />
          <span className="wf-sb-nav" />
        </div>
        <div className="wf-sb-main">
          <span className="wf-sb-search" />
          <div className="wf-sb-grid">
            <span />
            <span />
            <span />
            <span />
          </div>
        </div>
      </div>
    );
  }
  if (id === 'code') {
    return (
      <div className="wf wf-code" aria-hidden="true">
        <div className="wf-cd-prompt">
          <span className="wf-cd-caret" />
          <span className="wf-cd-cmd" />
        </div>
        <div className="wf-cd-rows">
          <span className="wf-cd-card" />
          <span className="wf-cd-card mint" />
          <span className="wf-cd-card" />
        </div>
      </div>
    );
  }
  if (id === 'brutal') {
    return (
      <div className="wf wf-brutal" aria-hidden="true">
        <span className="wf-br-bar" />
        <div className="wf-br-grid">
          <span className="wf-br-box yellow" />
          <span className="wf-br-box" />
          <span className="wf-br-box" />
        </div>
      </div>
    );
  }
  if (id === 'velvet') {
    return (
      <div className="wf wf-velvet" aria-hidden="true">
        <span className="wf-vl-clock" />
        <span className="wf-vl-line" />
        <div className="wf-vl-cols">
          <span />
          <span />
          <span />
        </div>
      </div>
    );
  }
  return (
    <div className="wf wf-desk" aria-hidden="true">
      <div className="wf-dk-top">
        <span className="wf-dk-w1" />
        <span className="wf-dk-w2" />
      </div>
      <div className="wf-dk-tiles">
        <span />
        <span />
        <span />
        <span />
      </div>
    </div>
  );
}

export const SettingsPopover = memo(function SettingsPopover({
  open,
  onOpenChange,
  theme,
  onThemeChange,
  prefs,
  onPrefsChange,
  networkMode,
  detectedMode,
  isManualMode,
  onNetworkModeChange,
  authEnabled,
  wallpaperVersions,
}: SettingsPopoverProps) {
  const [urlDraft, setUrlDraft] = useState(prefs.scenicWallpaper);
  const wrapRef = useRef<HTMLDivElement>(null);
  const popoverRef = useRef<HTMLDivElement>(null);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const wasOpenRef = useRef(false);

  useEffect(() => {
    const el = popoverRef.current;
    if (!el) return;
    (el as HTMLDivElement & { inert: boolean }).inert = !open;
    if (!open && wasOpenRef.current) {
      wasOpenRef.current = false;
      triggerRef.current?.focus({ preventScroll: true });
    } else if (open) {
      wasOpenRef.current = true;
    }
  }, [open]);

  useEffect(() => {
    setUrlDraft(prefs.scenicWallpaper);
  }, [prefs.scenicWallpaper]);

  useEffect(() => {
    if (!open) return;
    const onPointerDown = (e: PointerEvent) => {
      if (!wrapRef.current?.contains(e.target as Node)) onOpenChange(false);
    };
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.preventDefault();
        e.stopPropagation();
        onOpenChange(false);
      }
    };
    window.addEventListener('pointerdown', onPointerDown);
    window.addEventListener('keydown', onKeyDown, true);
    return () => {
      window.removeEventListener('pointerdown', onPointerDown);
      window.removeEventListener('keydown', onKeyDown, true);
    };
  }, [open, onOpenChange]);

  const applyCustomUrl = () => {
    const trimmed = urlDraft.trim();
    if (!trimmed) return;
    onPrefsChange({ ...prefs, scenicWallpaper: trimmed });
  };

  return (
    <div className="theme-trigger-wrap" ref={wrapRef}>
      <button
        ref={triggerRef}
        type="button"
        className="pill glass-surface"
        onClick={() => onOpenChange(!open)}
        aria-expanded={open}
        aria-haspopup="dialog"
      >
        <Settings size={15} />
        <span>设置</span>
      </button>

      <div
        className={`settings-scrim${open ? ' open' : ''}`}
        onClick={() => onOpenChange(false)}
        aria-hidden="true"
      />
      <div
        ref={popoverRef}
        className={`theme-popover settings-popover${open ? ' open' : ''}`}
        role="dialog"
        aria-label="页面设置"
        aria-hidden={!open}
      >
            <div className="settings-sheet-head">
              <span className="settings-sheet-handle" aria-hidden="true" />
              <div className="settings-sheet-bar">
                <span className="settings-sheet-title">页面设置</span>
                <button
                  type="button"
                  className="drawer-close"
                  onClick={() => onOpenChange(false)}
                  aria-label="关闭设置"
                >
                  <X size={18} />
                </button>
              </div>
            </div>
            <div className="settings-section">
            <div className="theme-popover-title">访问网络</div>
            <div className="settings-net-row">
              <div className="settings-seg" role="group" aria-label="网络模式">
                <button
                  type="button"
                  aria-pressed={networkMode === 'lan'}
                  className={`settings-seg-btn${networkMode === 'lan' ? ' active' : ''}`}
                  onClick={() => onNetworkModeChange('lan')}
                >
                  局域网
                </button>
                <button
                  type="button"
                  aria-pressed={networkMode === 'remote'}
                  className={`settings-seg-btn${networkMode === 'remote' ? ' active' : ''}`}
                  onClick={() => onNetworkModeChange('remote')}
                >
                  远程
                </button>
              </div>
              <span className="settings-net-hint">
                {isManualMode
                  ? '手动'
                  : `自动 · ${detectedMode === 'lan' ? '内网' : '远程'}`}
              </span>
            </div>
          </div>

          <div className="settings-divider" />

          <div className="settings-section">
            <div className="theme-popover-title">界面显示</div>

            <div className="wp-url-row">
              <input
                className="wp-url-input"
                type="text"
                value={prefs.siteName}
                maxLength={40}
                placeholder="站点名字（留空用配置标题）"
                aria-label="站点名字"
                onChange={(e) => onPrefsChange({ ...prefs, siteName: e.target.value })}
              />
            </div>

            <button
              type="button"
              role="switch"
              aria-checked={prefs.showTitle}
              className="toggle-row"
              onClick={() =>
                onPrefsChange({ ...prefs, showTitle: !prefs.showTitle })
              }
            >
              <span>显示标题</span>
              <span className={`switch${prefs.showTitle ? ' on' : ''}`}>
                <span className="switch-thumb" />
              </span>
            </button>

            <button
              type="button"
              role="switch"
              aria-checked={prefs.showDescription}
              className="toggle-row"
              onClick={() =>
                onPrefsChange({ ...prefs, showDescription: !prefs.showDescription })
              }
            >
              <span>显示简介</span>
              <span className={`switch${prefs.showDescription ? ' on' : ''}`}>
                <span className="switch-thumb" />
              </span>
            </button>

            <button
              type="button"
              role="switch"
              aria-checked={prefs.showHostStats}
              className="toggle-row"
              onClick={() =>
                onPrefsChange({ ...prefs, showHostStats: !prefs.showHostStats })
              }
            >
              <span>显示主机状态</span>
              <span className={`switch${prefs.showHostStats ? ' on' : ''}`}>
                <span className="switch-thumb" />
              </span>
            </button>
          </div>

          <div className="settings-divider" />

          <div className="settings-section">
            <div className="theme-popover-title">页面风格</div>
            <div className="theme-grid">
              {THEMES.map((t) => {
                const active = t.id === theme;
                const bgUrl = t.id === 'scenic'
                  ? resolveWallpaperUrl(prefs.scenicWallpaper, wallpaperVersions)
                  : t.wallpaper
                    ? t.wallpaper.replace(/['"\\()]/g, '')
                    : undefined;
                return (
                  <button
                    key={t.id}
                    type="button"
                    aria-pressed={active}
                    className={`theme-card${active ? ' active' : ''}`}
                    onClick={() => onThemeChange(t.id)}
                  >
                    <div
                      className="theme-swatch"
                      style={bgUrl ? { backgroundImage: `url('${bgUrl}')` } : undefined}
                    >
                      {t.wireframe && <ThemeWireframe id={t.wireframe} />}
                      {active && (
                        <span className="theme-swatch-check">
                          <Check size={11} strokeWidth={3} />
                        </span>
                      )}
                    </div>
                    <div className="theme-card-name">{t.name}</div>
                    <div className="theme-card-sub">{t.subtitle}</div>
                  </button>
                );
              })}
            </div>
          </div>

          {theme === 'scenic' && (
            <>
              <div className="settings-divider" />
              <div className="settings-section">
                <div className="theme-popover-title">自定义背景</div>
                <div className="wp-presets">
                  {WALLPAPER_PRESETS.map((wp) => {
                    const active = prefs.scenicWallpaper === wp.url;
                    return (
                      <button
                        key={wp.id}
                        type="button"
                        aria-pressed={active}
                        className={`wp-thumb${active ? ' active' : ''}`}
                        style={{ backgroundImage: `url('${wp.url}')` }}
                        onClick={() =>
                          onPrefsChange({
                            ...prefs,
                            scenicWallpaper: wp.url,
                            scenicGlass: wp.glass,
                          })
                        }
                        title={wp.name}
                      >
                        <span className="wp-thumb-label">{wp.name}</span>
                      </button>
                    );
                  })}
                </div>

                <div className="wp-url-row">
                  <input
                    type="text"
                    className="wp-url-input"
                    value={urlDraft}
                    onChange={(e) => setUrlDraft(e.target.value)}
                    onKeyDown={(e) => {
                      if (e.key === 'Enter') applyCustomUrl();
                    }}
                    placeholder="图片 URL 或 /custom-wallpapers/xxx.jpg"
                    aria-label="自定义壁纸地址"
                  />
                  <button type="button" className="wp-apply-btn" onClick={applyCustomUrl}>
                    应用
                  </button>
                </div>

                <div className="settings-net-row" style={{ marginTop: '0.25rem' }}>
                  <span style={{ fontSize: '0.78rem', color: 'var(--ink-2)' }}>玻璃质感</span>
                  <div className="settings-seg" role="group" aria-label="玻璃质感">
                    <button
                      type="button"
                      aria-pressed={prefs.scenicGlass === 'light'}
                      className={`settings-seg-btn${prefs.scenicGlass === 'light' ? ' active' : ''}`}
                      onClick={() => onPrefsChange({ ...prefs, scenicGlass: 'light' })}
                    >
                      浅色
                    </button>
                    <button
                      type="button"
                      aria-pressed={prefs.scenicGlass === 'dark'}
                      className={`settings-seg-btn${prefs.scenicGlass === 'dark' ? ' active' : ''}`}
                      onClick={() => onPrefsChange({ ...prefs, scenicGlass: 'dark' })}
                    >
                      深色
                    </button>
                  </div>
                </div>
              </div>
            </>
          )}

          {authEnabled && (
            <>
              <div className="settings-divider" />
              <div className="settings-section">
                <div className="theme-popover-title">账户</div>
                <button
                  type="button"
                  className="settings-logout-btn"
                  onClick={async () => {
                    await fetch('/api/auth/logout', { method: 'POST', headers: { 'X-Requested-With': 'nook' } }).catch(() => {});
                    window.location.reload();
                  }}
                >
                  退出登录
                </button>
              </div>
            </>
          )}

        </div>
    </div>
  );
});
