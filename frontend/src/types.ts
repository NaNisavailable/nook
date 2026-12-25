export type ThemeId =
  | 'paper'
  | 'industrial'
  | 'sidebar'
  | 'code'
  | 'desk'
  | 'scenic'
  | 'brutal'
  | 'velvet';

export type NetworkMode = 'lan' | 'remote';
export type SearchProviderId = 'google' | 'bing' | 'duckduckgo' | 'baidu' | 'github';

export interface AppConfig {
  title: string;
  default_theme: ThemeId;
  search: {
    default_provider: SearchProviderId;
    open_in_new_tab: boolean;
    suggestions: boolean;
  };
  network: {
    lan_hosts: string[];
    remote_hosts: string[];
  };
  host: {
    label: string;
    disk_path: string;
    poll_interval_seconds: number;
  };
  docker: {
    enabled: boolean;
    poll_interval_seconds: number;
  };
}

export interface ServiceItem {
  name: string;
  icon?: string;
  description?: string;
  url_remote?: string;
  url_lan?: string;
  container?: string;
  komari_key?: string;
}

export interface ServiceGroup {
  name: string;
  icon?: string;
  layout?: string;
  columns?: number;
  items: ServiceItem[];
}

export interface BookmarkItem {
  name: string;
  icon?: string;
  url: string;
}

export interface BookmarkGroup {
  name: string;
  items: BookmarkItem[];
}

export interface BootstrapResponse {
  config: AppConfig;
  services: ServiceGroup[];
  bookmarks: BookmarkGroup[];
  detected_mode: NetworkMode;
  request_host: string;
  config_version: number;
  auth_enabled?: boolean;
  wallpaper_versions?: Record<string, string>;
}

export interface HostStats {
  available: boolean;
  cpu_pct: number;
  mem_pct: number;
  mem_used_gb: number;
  mem_total_gb: number;
  disk_pct: number;
  disk_used_gb: number;
  disk_total_gb: number;
  updated_at: string;
}

export interface DockerContainer {
  id: string;
  name: string;
  image: string;
  state: string;
  status: string;
  cpu_pct: number;
  mem_mb: number;
  mem_limit_mb: number;
  is_self?: boolean;
}

export interface DockerSnapshot {
  available: boolean;
  running: number;
  total: number;
  containers: DockerContainer[];
  stats_fresh?: boolean;
  error?: string;
  updated_at: string;
}

export interface KomariNodeEntry {
  used: string;
  rem: string;
  pct: string;
  summary: string;
  online?: boolean;
}

export interface KomariSnapshot {
  updated_at: string;
  source: string;
  nodes: Record<string, KomariNodeEntry>;
}

export interface TelemetryResponse {
  host: HostStats;
  docker: DockerSnapshot;
  komari: KomariSnapshot;
  config_version?: number;
  updated_at: string;
  generated_at_ms?: number;
}
