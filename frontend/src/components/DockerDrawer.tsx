import { useEffect, useMemo, useRef, useState } from 'react';
import { Container, RotateCw, Square, X } from 'lucide-react';
import type { DockerSnapshot } from '../types';
import { formatDockerState, formatDockerStatus } from '../lib/dockerFormat';

interface DockerDrawerProps {
  open: boolean;
  onClose: () => void;
  docker?: DockerSnapshot;
  onRefresh?: () => void;
  initialQuery?: string;
}

type FilterTab = 'all' | 'running' | 'stopped';

function formatMem(mb: number): string {
  if (!Number.isFinite(mb) || mb < 0) return '--';
  if (mb >= 1024) return `${(mb / 1024).toFixed(1)} GB`;
  return `${Math.round(mb)} MB`;
}

export function DockerDrawer({
  open,
  onClose,
  docker,
  onRefresh,
  initialQuery,
}: DockerDrawerProps) {
  const [search, setSearch] = useState('');
  const [tab, setTab] = useState<FilterTab>('all');
  const [busy, setBusy] = useState<Record<string, 'stop' | 'restart'>>({});
  const [confirmAction, setConfirmAction] = useState<{ id: string; action: 'stop' | 'restart' } | null>(null);
  const [actionError, setActionError] = useState<string | null>(null);
  const panelRef = useRef<HTMLElement | null>(null);
  const searchInputRef = useRef<HTMLInputElement | null>(null);
  const prevFocusRef = useRef<HTMLElement | null>(null);
  const wasOpenRef = useRef(false);

  useEffect(() => {
    const el = panelRef.current;
    if (!el) return;
    (el as HTMLElement & { inert: boolean }).inert = !open;
  }, [open]);

  useEffect(() => {
    if (!open) {
      setConfirmAction(null);
      if (wasOpenRef.current) {
        wasOpenRef.current = false;
        prevFocusRef.current?.focus({ preventScroll: true });
        prevFocusRef.current = null;
      }
      return;
    }
    if (!wasOpenRef.current) {
      wasOpenRef.current = true;
      prevFocusRef.current = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    }
    setSearch(initialQuery ?? '');
    if (initialQuery) setTab('all');
    const canAutoFocus = typeof window !== 'undefined' && window.matchMedia('(hover: hover) and (pointer: fine)').matches;
    if (!canAutoFocus) return;
    const focusTimer = window.setTimeout(() => {
      searchInputRef.current?.focus({ preventScroll: true });
    }, 60);
    return () => window.clearTimeout(focusTimer);
  }, [open, initialQuery]);

  useEffect(() => {
    if (!confirmAction) return;
    const timer = window.setTimeout(() => setConfirmAction(null), 3500);
    return () => window.clearTimeout(timer);
  }, [confirmAction]);

  const runAction = async (id: string, name: string, action: 'stop' | 'restart', running: boolean) => {
    if (busy[id]) return;
    const needsConfirm = action === 'stop' || (action === 'restart' && running);
    if (needsConfirm && (!confirmAction || confirmAction.id !== id || confirmAction.action !== action)) {
      setConfirmAction({ id, action });
      return;
    }
    setConfirmAction(null);
    setBusy((prev) => ({ ...prev, [id]: action }));
    setActionError(null);
    try {
      const res = await fetch(`/api/docker/${encodeURIComponent(id)}/${action}`, {
        method: 'POST',
        headers: { 'X-Requested-With': 'nook' },
      });
      if (res.status === 401) {
        window.location.reload();
        return;
      }
      const data = await res.json().catch(() => null);
      if (!res.ok || !data?.ok) {
        throw new Error(data?.error || `HTTP ${res.status}`);
      }
      onRefresh?.();
    } catch (e) {
      const verb = action === 'stop' ? '停止' : running ? '重启' : '启动';
      setActionError(`${name} ${verb}失败：${e instanceof Error ? e.message : String(e)}`);
    } finally {
      setBusy((prev) => {
        const next = { ...prev };
        delete next[id];
        return next;
      });
    }
  };

  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [open, onClose]);

  const list = useMemo(() => {
    const raw = docker?.containers ?? [];
    const q = search.trim().toLowerCase();
    return raw.filter((c) => {
      if (tab === 'running' && c.state !== 'running') return false;
      if (tab === 'stopped' && c.state === 'running') return false;
      if (!q) return true;
      return `${c.name} ${c.image} ${c.status} ${formatDockerState(c.state)} ${formatDockerStatus(c.status)}`.toLowerCase().includes(q);
    });
  }, [docker?.containers, search, tab]);

  return (
    <>
      <div
        className={`drawer-scrim${open ? ' open' : ''}`}
        onClick={onClose}
        aria-hidden="true"
      />
      <aside
        ref={panelRef}
        className={`drawer-panel${open ? ' open' : ''}`}
        role="dialog"
        aria-modal="true"
        aria-label="Docker 容器监控"
        aria-hidden={!open}
      >
        <div className="drawer-head">
          <h2 className="drawer-title">
            <Container size={18} />
            <span>Docker 容器</span>
            {docker?.available && (
              <span className="section-count">
                {docker.running} / {docker.total}
              </span>
            )}
          </h2>
          <button
            type="button"
            className="drawer-close"
            onClick={onClose}
            aria-label="关闭"
          >
            <X size={18} />
          </button>
        </div>

        <div className="drawer-controls">
          <input
            ref={searchInputRef}
            type="text"
            className="drawer-search"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            placeholder="筛选容器名称或镜像..."
            aria-label="筛选容器"
          />
          <div className="drawer-tabs" role="group" aria-label="容器状态筛选">
            {(
              [
                ['all', '全部'],
                ['running', '运行中'],
                ['stopped', '已停止'],
              ] as const
            ).map(([id, label]) => (
              <button
                key={id}
                type="button"
                aria-pressed={tab === id}
                className={`drawer-tab${tab === id ? ' active' : ''}`}
                onClick={() => setTab(id)}
              >
                {label}
              </button>
            ))}
          </div>
        </div>

        {actionError && (
          <div className="drawer-action-error" role="alert">{actionError}</div>
        )}

        <div className="drawer-body">
          {!docker?.available ? (
            <div className="empty-state">
              当前未连接到 Docker Socket。挂载 <code>/var/run/docker.sock:/var/run/docker.sock:ro</code> 即可查看与管理容器（请配合 <code>NOOK_AUTH_KEY</code> 使用）。
            </div>
          ) : list.length === 0 ? (
            <div className="empty-state">没有匹配的容器。</div>
          ) : (
            list.map((c) => {
              const running = c.state === 'running';
              const confirmStop = confirmAction?.id === c.id && confirmAction.action === 'stop';
              const confirmRestart = confirmAction?.id === c.id && confirmAction.action === 'restart';
              return (
                <div key={c.id} className="container-row">
                  <div className="container-top">
                    <span className="container-name">
                      <span className={`status-dot${running ? '' : ' err'}`} />
                      <span>{c.name}</span>
                    </span>
                    <span className="result-badge">{formatDockerState(c.state)}</span>
                  </div>
                  <div className="container-image">{c.image}</div>
                  <div className="container-stats">
                    <span>{formatDockerStatus(c.status)}</span>
                    {running && docker.stats_fresh && (
                      <span>
                        CPU {Number.isFinite(c.cpu_pct) ? `${c.cpu_pct.toFixed(1)}%` : '--%'} · {formatMem(c.mem_mb)}
                      </span>
                    )}
                  </div>
                  <div className="container-actions">
                    {c.is_self ? (
                      <span className="result-badge">当前实例（受保护）</span>
                    ) : (
                      <>
                        {running && (
                          <button
                            type="button"
                            className={`container-action-btn${confirmStop ? ' is-confirming' : ''}`}
                            disabled={Boolean(busy[c.id])}
                            onClick={() => runAction(c.id, c.name, 'stop', running)}
                          >
                            <Square size={12} />
                            <span>
                              {busy[c.id] === 'stop'
                                ? '停止中…'
                                : confirmStop
                                  ? '确认停止？'
                                  : '停止'}
                            </span>
                          </button>
                        )}
                        <button
                          type="button"
                          className={`container-action-btn${confirmRestart ? ' is-confirming' : ''}`}
                          disabled={Boolean(busy[c.id])}
                          onClick={() => runAction(c.id, c.name, 'restart', running)}
                        >
                          <RotateCw size={12} />
                          <span>
                            {busy[c.id] === 'restart'
                              ? running ? '重启中…' : '启动中…'
                              : confirmRestart
                                ? '确认重启？'
                                : running
                                  ? '重启'
                                  : '启动'}
                          </span>
                        </button>
                      </>
                    )}
                  </div>
                </div>
              );
            })
          )}
        </div>
      </aside>
    </>
  );
}
