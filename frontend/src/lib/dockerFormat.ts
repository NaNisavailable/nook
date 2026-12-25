const STATE_LABELS: Record<string, string> = {
  running: '运行中',
  exited: '已停止',
  restarting: '重启中',
  paused: '已暂停',
  created: '已创建',
  removing: '移除中',
  dead: '已失效',
};

const TAG_LABELS: Record<string, string> = {
  healthy: '健康',
  unhealthy: '异常',
  'health: starting': '启动检查中',
  paused: '已暂停',
};

const UNIT_LABELS: Record<string, string> = {
  second: '秒',
  seconds: '秒',
  minute: '分钟',
  minutes: '分钟',
  hour: '小时',
  hours: '小时',
  day: '天',
  days: '天',
  week: '周',
  weeks: '周',
  month: '个月',
  months: '个月',
  year: '年',
  years: '年',
};

export function formatDockerState(state: string): string {
  return STATE_LABELS[state.toLowerCase()] ?? state;
}

function formatDockerDuration(raw: string): string {
  const s = raw.trim();
  const lower = s.toLowerCase();
  if (lower === 'less than a second') return '不到 1 秒';
  if (lower === 'about a minute') return '约 1 分钟';
  if (lower === 'about an hour') return '约 1 小时';
  const m = s.match(/^(?:about\s+)?(\d+)\s+(second|minute|hour|day|week|month|year)s?$/i);
  if (m) {
    const unit = UNIT_LABELS[m[2].toLowerCase()] ?? m[2];
    const prefix = /^about\s+/i.test(s) ? '约 ' : '';
    return `${prefix}${m[1]} ${unit}`;
  }
  return s;
}

export function formatDockerStatus(status: string): string {
  const s = status.trim();
  if (!s) return s;

  const up = s.match(/^Up\s+(.+?)(?:\s+\(([^)]+)\))?$/i);
  if (up) {
    const duration = formatDockerDuration(up[1]);
    const tag = up[2] ? TAG_LABELS[up[2].toLowerCase()] ?? up[2] : '';
    return tag ? `已运行 ${duration}（${tag}）` : `已运行 ${duration}`;
  }

  const exited = s.match(/^Exited\s+\((\d+)\)\s+(.+?)\s+ago$/i);
  if (exited) {
    return `已停止（退出码 ${exited[1]}）· ${formatDockerDuration(exited[2])}前`;
  }

  const restarting = s.match(/^Restarting\s+\((\d+)\)\s+(.+?)\s+ago$/i);
  if (restarting) {
    return `重启中（退出码 ${restarting[1]}）· ${formatDockerDuration(restarting[2])}前`;
  }

  if (/^created$/i.test(s)) return '已创建';
  if (/^removal in progress$/i.test(s)) return '正在移除';
  if (/^dead$/i.test(s)) return '已失效';

  return s;
}
