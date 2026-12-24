import type { ThemeId } from '../types';

export type WireframeId =
  | 'paper'
  | 'industrial'
  | 'sidebar'
  | 'code'
  | 'desk'
  | 'brutal'
  | 'velvet';

export interface ThemeOption {
  id: ThemeId;
  name: string;
  subtitle: string;
  isDark: boolean;
  wallpaper?: string;
  wireframe?: WireframeId;
  accent: string;
}

export interface WallpaperPreset {
  id: string;
  name: string;
  url: string;
  glass: 'light' | 'dark';
}

export const WALLPAPER_PRESETS: WallpaperPreset[] = [
  {
    id: 'auckland-sunny',
    name: '海港晴日',
    url: '/wallpapers/auckland-sunny.webp',
    glass: 'light',
  },
  {
    id: 'sunny-coast',
    name: '晴海沙滩',
    url: '/wallpapers/sunny-coast.webp',
    glass: 'light',
  },
  {
    id: 'mountains-sea',
    name: '山海雾岚',
    url: '/wallpapers/mountains-sea.webp',
    glass: 'dark',
  },
  {
    id: 'auckland-dusk',
    name: '海港暮色',
    url: '/wallpapers/auckland-skyline.webp',
    glass: 'dark',
  },
];

export const THEMES: ThemeOption[] = [
  {
    id: 'paper',
    name: '素纸画报',
    subtitle: '新中式极简杂志',
    isDark: false,
    wireframe: 'paper',
    accent: '#4A6B5D',
  },
  {
    id: 'industrial',
    name: '工业极简',
    subtitle: '实体机械按键风',
    isDark: false,
    wireframe: 'industrial',
    accent: '#FF5500',
  },
  {
    id: 'sidebar',
    name: '侧栏工作台',
    subtitle: '左栏导航暗色',
    isDark: true,
    wireframe: 'sidebar',
    accent: '#D98A4E',
  },
  {
    id: 'code',
    name: '代码终端',
    subtitle: '编辑器命令台',
    isDark: true,
    wireframe: 'code',
    accent: '#7AA2F7',
  },
  {
    id: 'desk',
    name: '轻盈桌面',
    subtitle: '小组件大方砖',
    isDark: false,
    wireframe: 'desk',
    accent: '#4E65D4',
  },
  {
    id: 'brutal',
    name: '波普积木',
    subtitle: '硬边撞色海报',
    isDark: false,
    wireframe: 'brutal',
    accent: '#F2BE22',
  },
  {
    id: 'velvet',
    name: '深夜书房',
    subtitle: '墨绿黄铜窄栏',
    isDark: true,
    wireframe: 'velvet',
    accent: '#D4AF6A',
  },
  {
    id: 'scenic',
    name: '自定义壁纸',
    subtitle: '自由壁纸 · 液态玻璃',
    isDark: false,
    wallpaper: '/wallpapers/auckland-sunny.webp',
    accent: '#1D7A96',
  },
];

export const THEME_STORAGE_KEY = 'nook-theme';

const LEGACY_THEME_MAP: Record<string, ThemeId> = {
  sunlit: 'paper',
  editorial: 'paper',
  heytea: 'paper',
  obsidian: 'sidebar',
  twilight: 'scenic',
  'mountains-sea': 'scenic',
  auckland: 'scenic',
  'sunny-coast': 'scenic',
};

export function normalizeTheme(id?: string | null): ThemeId {
  if (!id) return 'paper';
  const mapped = LEGACY_THEME_MAP[id] ?? id;
  return THEMES.some((t) => t.id === mapped) ? (mapped as ThemeId) : 'paper';
}

export function getThemeMeta(id: ThemeId): ThemeOption {
  return THEMES.find((t) => t.id === id) ?? THEMES[0];
}

export function isValidTheme(id: string | null | undefined): id is ThemeId {
  return !!id && THEMES.some((t) => t.id === id);
}
