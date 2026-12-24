import { useEffect, useMemo, useState } from 'react';
import { Container, X } from 'lucide-react';
import type { DockerSnapshot } from '../types';

interface DockerDrawerProps {
  open: boolean;
  onClose: () => void;
  docker?: DockerSnapshot;
}

type FilterTab = 'all' | 'running' | 'stopped';

export function DockerDrawer({ open, onClose, docker }: DockerDrawerProps) {
  const [search, setSearch] = useState('');
  const [tab, setTab] = useState<FilterTab>('all');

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

        <div className="drawer-body">
          {!docker?.available ? (
            <div className="empty-state">
              当前未连接到 Docker Socket。
              <br />
              部署到群晖时挂载 <code>/var/run/docker.sock:/var/run/docker.sock:ro</code>{' '}
              即可实时查看容器状态与 CPU / 内存占用。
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
                </div>
              );
            })
          )}
        </div>
      </aside>
    </>
  );
}
