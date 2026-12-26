export interface UiPrefs {
  siteName: string;
  showTitle: boolean;
  showDescription: boolean;
  showHostStats: boolean;
  scenicWallpaper: string;
  scenicGlass: 'light' | 'dark';
}

export type CollapsedMap = Record<string, boolean>;

export const PREFS_STORAGE_KEY = 'nook-prefs';
export const COLLAPSED_STORAGE_KEY = 'nook-collapsed';
const LEGACY_PREFS_KEY = 'homelab-dash-prefs';
const LEGACY_COLLAPSED_KEY = 'homelab-dash-collapsed';
export const DEFAULT_SCENIC_WALLPAPER = '/wallpapers/auckland-sunny.webp';

export const DEFAULT_PREFS: UiPrefs = {
  siteName: '',
  showTitle: true,
  showDescription: true,
  showHostStats: true,
  scenicWallpaper: DEFAULT_SCENIC_WALLPAPER,
  scenicGlass: 'light',
};

function sanitizeWallpaperUrl(url: string): string {
  return url.trim().replace(/['"\\()]/g, '');
}

export function readPrefs(): UiPrefs {
  try {
    const raw = localStorage.getItem(PREFS_STORAGE_KEY) || localStorage.getItem(LEGACY_PREFS_KEY);
    if (!raw) return DEFAULT_PREFS;
    const parsed = JSON.parse(raw) as Partial<UiPrefs>;
    return {
      siteName: typeof parsed.siteName === 'string' ? parsed.siteName.slice(0, 40) : '',
      showTitle: typeof parsed.showTitle === 'boolean' ? parsed.showTitle : true,
      showDescription:
        typeof parsed.showDescription === 'boolean' ? parsed.showDescription : true,
      showHostStats:
        typeof parsed.showHostStats === 'boolean' ? parsed.showHostStats : true,
      scenicWallpaper:
        typeof parsed.scenicWallpaper === 'string' && parsed.scenicWallpaper.trim()
          ? parsed.scenicWallpaper.trim()
          : DEFAULT_SCENIC_WALLPAPER,
      scenicGlass: parsed.scenicGlass === 'dark' ? 'dark' : 'light',
    };
  } catch {
    return DEFAULT_PREFS;
  }
}

export function savePrefs(prefs: UiPrefs): void {
  try {
    localStorage.setItem(PREFS_STORAGE_KEY, JSON.stringify(prefs));
  } catch {
    // ignore storage errors
  }
}

export function resolveWallpaperUrl(rawUrl: string, wallpaperVersions?: Record<string, string>): string {
  const safeUrl = sanitizeWallpaperUrl(rawUrl || DEFAULT_SCENIC_WALLPAPER);
  let versionKey = safeUrl;
  try {
    versionKey = decodeURIComponent(safeUrl);
  } catch {
    // Keep the original URL when it contains malformed percent-encoding.
  }
  const wpVer = wallpaperVersions?.[versionKey];
  return wpVer && !safeUrl.includes('?') ? `${safeUrl}?v=${wpVer}` : safeUrl;
}

export function applyPrefsToDocument(prefs: UiPrefs, wallpaperVersions?: Record<string, string>): void {
  const root = document.documentElement;
  if (prefs.showTitle) {
    root.removeAttribute('data-hide-title');
  } else {
    root.setAttribute('data-hide-title', '1');
  }
  if (prefs.showDescription) {
    root.removeAttribute('data-hide-desc');
  } else {
    root.setAttribute('data-hide-desc', '1');
  }
  if (prefs.showHostStats) {
    root.removeAttribute('data-hide-host');
  } else {
    root.setAttribute('data-hide-host', '1');
  }
  const finalUrl = resolveWallpaperUrl(prefs.scenicWallpaper, wallpaperVersions);
  root.style.setProperty('--custom-wallpaper', `url('${finalUrl}')`);
  root.setAttribute('data-scenic-glass', prefs.scenicGlass === 'dark' ? 'dark' : 'light');
}

export function readCollapsed(): CollapsedMap {
  try {
    const raw = localStorage.getItem(COLLAPSED_STORAGE_KEY) || localStorage.getItem(LEGACY_COLLAPSED_KEY);
    if (!raw) return {};
    const parsed = JSON.parse(raw);
    return parsed && typeof parsed === 'object' ? (parsed as CollapsedMap) : {};
  } catch {
    return {};
  }
}

export function saveCollapsed(map: CollapsedMap): void {
  try {
    localStorage.setItem(COLLAPSED_STORAGE_KEY, JSON.stringify(map));
  } catch {
    // ignore storage errors
  }
}
