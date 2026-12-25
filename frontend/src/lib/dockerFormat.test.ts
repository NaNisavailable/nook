import assert from 'node:assert/strict';
import test from 'node:test';
import { formatDockerState, formatDockerStatus } from './dockerFormat.ts';

test('formatDockerState translates all standard Docker states and falls back', () => {
  assert.equal(formatDockerState('running'), '运行中');
  assert.equal(formatDockerState('exited'), '已停止');
  assert.equal(formatDockerState('restarting'), '重启中');
  assert.equal(formatDockerState('paused'), '已暂停');
  assert.equal(formatDockerState('created'), '已创建');
  assert.equal(formatDockerState('removing'), '移除中');
  assert.equal(formatDockerState('dead'), '已失效');
  assert.equal(formatDockerState('Running'), '运行中');
  assert.equal(formatDockerState('custom'), 'custom');
});

test('formatDockerStatus translates Up, Exited, Restarting, and simple statuses', () => {
  assert.equal(formatDockerStatus('Up 13 hours (healthy)'), '已运行 13 小时（健康）');
  assert.equal(formatDockerStatus('Up 2 hours (unhealthy)'), '已运行 2 小时（异常）');
  assert.equal(formatDockerStatus('Up About a minute (health: starting)'), '已运行 约 1 分钟（启动检查中）');
  assert.equal(formatDockerStatus('Up 3 days (Paused)'), '已运行 3 天（已暂停）');
  assert.equal(formatDockerStatus('Up About an hour'), '已运行 约 1 小时');
  assert.equal(formatDockerStatus('Up Less than a second'), '已运行 不到 1 秒');
  assert.equal(formatDockerStatus('Exited (0) 2 hours ago'), '已停止（退出码 0）· 2 小时前');
  assert.equal(formatDockerStatus('Restarting (1) 5 seconds ago'), '重启中（退出码 1）· 5 秒前');
  assert.equal(formatDockerStatus('Created'), '已创建');
  assert.equal(formatDockerStatus('Removal In Progress'), '正在移除');
  assert.equal(formatDockerStatus('Dead'), '已失效');
  assert.equal(formatDockerStatus('Unknown raw status'), 'Unknown raw status');
});
