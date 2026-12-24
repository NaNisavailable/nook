import { useEffect, useRef, useState } from 'react';
import { Check, ChevronDown, Settings } from 'lucide-react';
import type { NetworkMode, ThemeId } from '../types';
import type { UiPrefs } from '../lib/prefs';
import { THEMES, WALLPAPER_PRESETS, type WireframeId } from '../lib/themes';

interface KomariStatus {
  enabled: boolean;
  url: string;
  has_api_key: boolean;
  source: string;
  updated_at?: string;
}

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

export function SettingsPopover({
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
}: SettingsPopoverProps) {
  const [urlDraft, setUrlDraft] = useState(prefs.scenicWallpaper);
  const [komariOpen, setKomariOpen] = useState(false);
  const [komariLoaded, setKomariLoaded] = useState(false);
  const [komariStatus, setKomariStatus] = useState<KomariStatus | null>(null);
  const [komariUrl, setKomariUrl] = useState('');
  const [komariKey, setKomariKey] = useState('');
  const [komariSaving, setKomariSaving] = useState(false);
  const [komariMsg, setKomariMsg] = useState<{ kind: 'ok' | 'err'; text: string } | null>(null);
  const wrapRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    setUrlDraft(prefs.scenicWallpaper);
  }, [prefs.scenicWallpaper]);

  useEffect(() => {
    if (!open || !komariOpen || komariLoaded) return;
    let cancelled = false;
    fetch('/api/settings/komari', { cache: 'no-store' })
      .then((res) => (res.ok ? res.json() : Promise.reject(new Error(`HTTP ${res.status}`))))
      .then((data: KomariStatus) => {
        if (cancelled) return;
        setKomariStatus(data);
        setKomariUrl(data.url || '');
        setKomariLoaded(true);
      })
      .catch(() => {
        if (!cancelled) {
          setKomariMsg({ kind: 'err', text: '读取探针状态失败' });
        }
      });
    return () => {
      cancelled = true;
    };
  }, [open, komariOpen, komariLoaded]);

  const saveKomari = async () => {
    setKomariSaving(true);
    setKomariMsg(null);
    try {
      const res = await fetch('/api/settings/komari', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ url: komariUrl.trim(), api_key: komariKey.trim() }),
      });
      const data = await res.json();
      if (!res.ok || !data.ok) {
        setKomariMsg({ kind: 'err', text: data.error || '保存失败' });
        return;
      }
      setKomariStatus(data.status);
      setKomariUrl(data.status?.url || komariUrl.trim());
      setKomariKey('');
      setKomariLoaded(true);
      setKomariMsg({ kind: 'ok', text: '已保存，正在后台同步节点数据' });
    } catch {
      setKomariMsg({ kind: 'err', text: '网络请求失败' });
    } finally {
      setKomariSaving(false);
    }
  };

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
        type="button"
        className="pill glass-surface"
        onClick={() => onOpenChange(!open)}
        aria-expanded={open}
        aria-haspopup="dialog"
      >
        <Settings size={15} />
        <span>设置</span>
      </button>

      {open && (
        <div className="theme-popover settings-popover" role="dialog" aria-label="页面设置">
          <div className="settings-section">
            <div className="theme-popover-title">访问网络</div>
            <div className="settings-net-row">
              <div className="settings-seg" role="group" aria-label="网络模式">
                <button
                  type="button"
                  className={`settings-seg-btn${networkMode === 'lan' ? ' active' : ''}`}
                  onClick={() => onNetworkModeChange('lan')}
                >
                  局域网
                </button>
                <button
                  type="button"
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
                const bgUrl = t.id === 'scenic' ? prefs.scenicWallpaper : t.wallpaper;
                return (
                  <button
                    key={t.id}
                    type="button"
                    className={`theme-card${active ? ' active' : ''}`}
                    onClick={() => {
                      onThemeChange(t.id);
                      onOpenChange(false);
                    }}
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
                  />
                  <button type="button" className="wp-apply-btn" onClick={applyCustomUrl}>
                    应用
                  </button>
                </div>

                <div className="settings-net-row" style={{ marginTop: '0.25rem' }}>
                  <span style={{ fontSize: '0.78rem', color: 'var(--ink-2)' }}>玻璃质感</span>
                  <div className="settings-seg">
                    <button
                      type="button"
                      className={`settings-seg-btn${prefs.scenicGlass === 'light' ? ' active' : ''}`}
                      onClick={() => onPrefsChange({ ...prefs, scenicGlass: 'light' })}
                    >
                      浅色
                    </button>
                    <button
                      type="button"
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
                  className="komari-save-btn"
                  onClick={async () => {
                    await fetch('/api/auth/logout', { method: 'POST' }).catch(() => {});
                    window.location.reload();
                  }}
                >
                  退出登录
                </button>
              </div>
            </>
          )}

          <div className="settings-divider" />

          <div className="komari-accordion">
            <button
              type="button"
              className={`komari-toggle${komariOpen ? ' open' : ''}`}
              aria-expanded={komariOpen}
              onClick={() => setKomariOpen((prev) => !prev)}
            >
              <span>节点探针 (Komari)</span>
              <span className="komari-toggle-meta">
                {komariStatus?.has_api_key ? '已配置' : ''}
                <ChevronDown size={14} className="komari-chevron" />
              </span>
            </button>

            {komariOpen && (
              <div className="komari-form">
                <input
                  type="text"
                  className="komari-input"
                  value={komariUrl}
                  onChange={(e) => setKomariUrl(e.target.value)}
                  placeholder="https://komari.example.com"
                  aria-label="Komari 地址"
                />
                <input
                  type="password"
                  className="komari-input"
                  value={komariKey}
                  onChange={(e) => setKomariKey(e.target.value)}
                  onKeyDown={(e) => {
                    if (e.key === 'Enter') void saveKomari();
                  }}
                  placeholder={
                    komariStatus?.has_api_key
                      ? '已配置 · 留空保持不变'
                      : '填入 Komari API Key'
                  }
                  aria-label="Komari API Key"
                />
                <div className="komari-actions">
                  <span className={`komari-status${komariMsg ? ` ${komariMsg.kind}` : ''}`}>
                    {komariMsg
                      ? komariMsg.text
                      : komariStatus
                        ? komariStatus.source === 'rpc'
                          ? `RPC 实时${komariStatus.updated_at ? ` · ${komariStatus.updated_at}` : ''}`
                          : komariStatus.source === 'fallback'
                            ? '回退缓存数据'
                            : '未连接探针'
                        : '加载中…'}
                  </span>
                  <button
                    type="button"
                    className="komari-save-btn"
                    disabled={komariSaving}
                    onClick={() => void saveKomari()}
                  >
                    {komariSaving ? '保存中' : '保存'}
                  </button>
                </div>
              </div>
            )}
          </div>
        </div>
      )}
    </div>
  );
}
