import { memo } from 'react';
import { ChevronDown } from 'lucide-react';
import type { BookmarkGroup } from '../types';

interface BookmarksDockProps {
  groups: BookmarkGroup[];
  openInNewTab: boolean;
  collapsed: boolean;
  onToggleCollapse: () => void;
}

export const BookmarksDock = memo(function BookmarksDock({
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
          {groups.map((grp, grpIdx) => (
            <div key={`${grp.name}-${grpIdx}`} className="bookmark-row">
              <span className="bookmark-row-label">{grp.name}</span>
              <div className="bookmark-row-items">
                {grp.items.map((item, itemIdx) => (
                  <a
                    key={`${grp.name}-${item.name}-${itemIdx}`}
                    className="bookmark-pill"
                    href={item.url}
                    target={openInNewTab ? '_blank' : undefined}
                    rel={openInNewTab ? 'noopener noreferrer' : undefined}
                    title={item.url}
                  >
                    {item.icon && (
                      <img
                        src={item.icon}
                        alt=""
                        width={15}
                        height={15}
                        decoding="async"
                        loading="lazy"
                        onError={(e) => {
                          (e.currentTarget as HTMLImageElement).style.display = 'none';
                        }}
                      />
                    )}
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
});
