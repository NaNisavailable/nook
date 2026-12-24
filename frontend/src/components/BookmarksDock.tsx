import { ChevronDown } from 'lucide-react';
import type { BookmarkGroup } from '../types';

interface BookmarksDockProps {
  groups: BookmarkGroup[];
  openInNewTab: boolean;
  collapsed: boolean;
  onToggleCollapse: () => void;
}

export function BookmarksDock({
  groups,
  openInNewTab,
  collapsed,
  onToggleCollapse,
}: BookmarksDockProps) {
  if (!groups.length) return null;

  const totalCount = groups.reduce((sum, g) => sum + g.items.length, 0);

  return (
    <section id="bookmarks-section" aria-label="常用书签">
      <div className="section-header">
        <button
          type="button"
          className={`section-toggle${collapsed ? ' collapsed' : ''}`}
          aria-expanded={!collapsed}
          onClick={onToggleCollapse}
        >
          <ChevronDown size={14} className="section-chevron" />
          <span className="section-title">常用书签</span>
          <span className="section-count">{totalCount}</span>
        </button>
      </div>
      {!collapsed && (
        <footer className="bookmarks-tray glass-surface">
          {groups.map((grp) => (
            <div key={grp.name} className="bookmark-row">
              <span className="bookmark-row-label">{grp.name}</span>
              <div className="bookmark-row-items">
                {grp.items.map((item) => (
                  <a
                    key={`${grp.name}-${item.name}`}
                    className="bookmark-pill"
                    href={item.url}
                    target={openInNewTab ? '_blank' : undefined}
                    rel={openInNewTab ? 'noopener noreferrer' : undefined}
                    title={item.url}
                  >
                    {item.icon && <img src={item.icon} alt="" loading="lazy" />}
                    <span>{item.name}</span>
                  </a>
                ))}
              </div>
            </div>
          ))}
        </footer>
      )}
    </section>
  );
}
