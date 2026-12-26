import { memo, useEffect, useState } from 'react';
import { ChevronDown, Globe } from 'lucide-react';
import type {
  DockerContainer,
  KomariNodeEntry,
  NetworkMode,
  ServiceGroup,
  ServiceItem,
} from '../types';
import { formatShortHost, resolveServiceUrl } from '../lib/network';
import { formatDockerStatus } from '../lib/dockerFormat';

interface ServiceGridProps {
  groups: ServiceGroup[];
  mode: NetworkMode;
  openInNewTab: boolean;
  containersByName: Map<string, DockerContainer>;
  dockerStatsFresh?: boolean;
  komariNodes: Record<string, KomariNodeEntry>;
  collapsed: Record<string, boolean>;
  onToggleCollapse: (key: string) => void;
}

function parsePct(pctStr?: string): number {
  if (!pctStr) return 0;
  const n = Number.parseFloat(pctStr.replace('%', ''));
  return Number.isFinite(n) ? Math.max(0, Math.min(100, n)) : 0;
}

function ServiceIcon({
  src,
  eager,
  status,
  statusTitle,
}: {
  src?: string;
  eager?: boolean;
  status?: 'ok' | 'err';
  statusTitle?: string;
}) {
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    setFailed(false);
  }, [src]);

  return (
    <span className="service-icon-wrap">
      <span className="service-icon-box" aria-hidden="true">
        {!src || failed ? (
          <Globe size={18} style={{ color: 'var(--ink-2)' }} />
        ) : (
          <img
            src={src}
            alt=""
            width={36}
            height={36}
            decoding="async"
            loading={eager ? 'eager' : 'lazy'}
            onError={() => setFailed(true)}
          />
        )}
      </span>
      {status && (
        <span
          className={`service-icon-dot${status === 'err' ? ' err' : ''}`}
          title={statusTitle}
        />
      )}
    </span>
  );
}

function ModeBadge({
  usedMode,
  isFallback,
}: {
  usedMode: NetworkMode;
  isFallback: boolean;
}) {
  const label = usedMode === 'lan' ? '局域网' : '远程';
  return (
    <span
      className={`service-badge-mode${isFallback ? ' is-fallback' : ''}`}
      title={
        isFallback
          ? `未填写${usedMode === 'lan' ? '远程' : '局域网'}地址，回退使用${label}地址`
          : `使用${label}地址`
      }
    >
      {label}
    </span>
  );
}

function VpsNodeCard({
  item,
  node,
  mode,
  openInNewTab,
  eager,
}: {
  item: ServiceItem;
  eager?: boolean;
  node?: KomariNodeEntry;
  mode: NetworkMode;
  openInNewTab: boolean;
}) {
  const { url, usedMode, isFallback } = resolveServiceUrl(item, mode);
  const pct = parsePct(node?.pct);
  const online = node ? node.online !== false && node.used !== '离线' : undefined;
  const level = pct >= 90 ? ' danger' : pct >= 70 ? ' warn' : '';

  return (
    <a
      className="vps-card glass-surface"
      href={url}
      target={openInNewTab ? '_blank' : undefined}
      rel={openInNewTab ? 'noopener noreferrer' : undefined}
      title={url}
    >
      <div className="vps-top">
        <div className="vps-id">
          {item.icon && (
            <img
              src={item.icon}
              alt=""
              width={22}
              height={16}
              decoding="async"
              className="vps-flag"
              loading={eager ? 'eager' : 'lazy'}
              onError={(e) => {
                (e.currentTarget as HTMLImageElement).style.display = 'none';
              }}
            />
          )}
          <span className="vps-name">{item.name}</span>
          <span
            className={`status-dot${online === false ? ' err' : online === undefined ? ' muted' : ''}`}
            title={online === false ? '离线' : online === true ? '在线' : '暂无状态'}
          />
        </div>
        <span className="service-meta">
          <ModeBadge usedMode={usedMode} isFallback={isFallback} />
        </span>
      </div>

      {item.description && <div className="vps-sub">{item.description}</div>}

      {node && (
        <>
          <div className="bar-track">
            <div
              className={`bar-fill${level}`}
              style={{ transform: `scaleX(${(node.pct && node.pct !== '--' ? pct : 0) / 100})` }}
            />
          </div>

          <div className="vps-stats">
            <span>
              已用 <strong>{node.used}</strong>
            </span>
            <strong className={`vps-pct${level}`}>{node.pct}</strong>
          </div>
        </>
      )}
    </a>
  );
}

export const ServiceGrid = memo(function ServiceGrid({
  groups,
  mode,
  openInNewTab,
  containersByName,
  dockerStatsFresh,
  komariNodes,
  collapsed,
  onToggleCollapse,
}: ServiceGridProps) {
  if (groups.length === 0) {
    return <div className="empty-state">暂无配置的服务分组。</div>;
  }

  return (
    <div className="groups-stack">
      {groups.map((grp, idx) => {
        // First expanded group is above the fold: its icons load eagerly.
        const eagerGroup = idx === groups.findIndex((g) => !collapsed[g.name]);
        const colClass =
          grp.columns && grp.columns >= 2 && grp.columns <= 6
            ? `cols-${grp.columns}`
            : '';
        const isCollapsed = Boolean(collapsed[grp.name]);

        return (
          <section
            key={`${grp.name}-${idx}`}
            id={`group-${idx}`}
            className={`service-group-section${grp.layout === 'vps' ? ' service-group-vps' : ''}${isCollapsed ? ' is-collapsed' : ''}`}
          >
            <div className="section-header">
              <button
                type="button"
                className={`section-toggle${isCollapsed ? ' collapsed' : ''}`}
                aria-expanded={!isCollapsed}
                onClick={() => onToggleCollapse(grp.name)}
              >
                <ChevronDown size={14} className="section-chevron" />
                <span className="section-title">{grp.name}</span>
                <span className="section-count">{grp.items.length}</span>
              </button>
            </div>

            {!isCollapsed &&
              (grp.layout === 'vps' ? (
                <div className={`service-grid vps-grid ${colClass || 'cols-5'}`}>
                  {grp.items.map((item, itemIdx) => (
                    <VpsNodeCard
                      eager={eagerGroup && itemIdx < 12}
                      key={`${item.name}-${itemIdx}`}
                      item={item}
                      node={item.komari_key ? komariNodes[item.komari_key] : undefined}
                      mode={mode}
                      openInNewTab={openInNewTab}
                    />
                  ))}
                </div>
              ) : (
                <div className={`service-grid ${colClass}`}>
                  {grp.items.map((item, itemIdx) => {
                    const { url, usedMode, isFallback } = resolveServiceUrl(item, mode);
                    const container = item.container
                      ? containersByName.get(item.container.toLowerCase())
                      : undefined;
                    const isRunning = container?.state === 'running';
                    const containerTitle = container
                      ? isRunning
                        ? dockerStatsFresh
                          ? `${container.name}: CPU ${Number.isFinite(container.cpu_pct) ? container.cpu_pct.toFixed(1) : '--'}% · ${Math.round(container.mem_mb)}MB`
                          : `${container.name}: ${formatDockerStatus(container.status)}`
                        : `${container.name}: ${formatDockerStatus(container.status)}`
                      : undefined;

                    return (
                      <a
                        key={`${item.name}-${itemIdx}`}
                        className="service-card glass-surface"
                        href={url}
                        target={openInNewTab ? '_blank' : undefined}
                        rel={openInNewTab ? 'noopener noreferrer' : undefined}
                        aria-label={`${item.name}${item.description ? ` — ${item.description}` : ''}`}
                        data-tooltip={item.name}
                        title={`${item.name}${item.description ? ` — ${item.description}` : ''} (${formatShortHost(url)})`}
                      >
                        <ServiceIcon
                          src={item.icon}
                          eager={eagerGroup && itemIdx < 12}
                          status={container ? (isRunning ? 'ok' : 'err') : undefined}
                          statusTitle={containerTitle}
                        />
                        <div className="service-body">
                          <div className="service-title-row">
                            <span className="service-title">{item.name}</span>
                          </div>
                          {item.description && (
                            <span className="service-desc">{item.description}</span>
                          )}
                        </div>

                        <span className="service-meta">
                          <ModeBadge usedMode={usedMode} isFallback={isFallback} />
                          {container ? (
                            <span
                              className={`status-dot${isRunning ? '' : ' err'}`}
                              title={containerTitle}
                            />
                          ) : null}
                        </span>
                      </a>
                    );
                  })}
                </div>
              ))}
          </section>
        );
      })}
    </div>
  );
});
