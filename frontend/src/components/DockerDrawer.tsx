import { useEffect, useMemo, useState } from 'react';
import { Container, RotateCw, Square, X } from 'lucide-react';
import type { DockerSnapshot } from '../types';

interface DockerDrawerProps {
  open: boolean;
  onClose: () => void;
  docker?: DockerSnapshot;
  onRefresh?: () => void;
}

type FilterTab = 'all' | 'running' | 'stopped';

export function DockerDrawer({ open, onClose, docker, onRefresh }: DockerDrawerProps) {
  const [search, setSearch] = useState('');
  const [tab, setTab] = useState<FilterTab>('all');
  const [busy, setBusy] = useState<Record<string, 'stop' | 'restart'>>({});
  const [actionError, setActionError] = useState<string | null>(null);

  const runAction = async (id: string, name: string, action: 'stop' | 'restart') => {
    if (busy[id]) return;
    if (action === 'stop' && !window.confirm(`停止容器「${name}」？${name === 'nook' ? '这是 Nook 自身，停掉后页面将无法访问！' : ''}`)) return;
    setBusy((prev) => ({ ...prev, [id]: action }));
    setActionError(null);
    try {
      const res = await fetch(`/api/docker/${encodeURIComponent(id)}/${action}`, {
        method: 'POST',
        headers: { 'X-Requested-With': 'nook' },
      });
      const data = await res.json().catch(() => null);
      if (!res.ok || !data?.ok) {
        throw new Error(data?.error || `HTTP ${res.status}`);
      }
      onRefresh?.();
    } catch (e) {
      setActionError(`${name} ${action === 'stop' ? '停止' : '重启'}失败：${e instanceof Error ? e.message : String(e)}`);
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
      return `${c.name} ${c.image} ${c.status}`.toLowerCase().includes(q);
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
            type="text"
            className="drawer-search"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            placeholder="筛选容器名称或镜像..."
          />
          <div className="drawer-tabs">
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
              当前未连接到 Docker Socket。
              <br />
              部署到群晖时挂载 <code>/var/run/docker.sock:/var/run/docker.sock:ro</code>{' '}
              即可实时查看容器状态、CPU / 内存占用，并停止 / 重启容器。注意：挂载的 :ro 只限制文件写入，不限制 Docker API 的写操作，能访问 Nook 的人就能停容器，请配合 NOOK_AUTH_KEY 使用。
            </div>
          ) : list.length === 0 ? (
            <div className="empty-state">没有匹配的容器。</div>
          ) : (
            list.map((c) => {
              const running = c.state === 'running';
              return (
                <div key={c.id} className="container-row">
                  <div className="container-top">
                    <span className="container-name">
                      <span className={`status-dot${running ? '' : ' err'}`} />
                      <span>{c.name}</span>
                    </span>
                    <span className="result-badge">{c.state}</span>
                  </div>
                  <div className="container-image">{c.image}</div>
                  <div className="container-stats">
                    <span>{c.status}</span>
                    {running && (
                      <span>
                        CPU {c.cpu_pct.toFixed(1)}% · {Math.round(c.mem_mb)} MB
                      </span>
                    )}
                  </div>
                  <div className="container-actions">
                    {running && (
                      <button
                        type="button"
                        className="container-action-btn"
                        disabled={Boolean(busy[c.id])}
                        onClick={() => runAction(c.id, c.name, 'stop')}
                      >
                        <Square size={12} />
                        <span>{busy[c.id] === 'stop' ? '停止中…' : '停止'}</span>
                      </button>
                    )}
                    <button
                      type="button"
                      className="container-action-btn"
                      disabled={Boolean(busy[c.id])}
                      onClick={() => runAction(c.id, c.name, 'restart')}
                    >
                      <RotateCw size={12} />
                      <span>{busy[c.id] === 'restart' ? '重启中…' : running ? '重启' : '启动'}</span>
                    </button>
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
