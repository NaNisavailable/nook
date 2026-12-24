import { test } from 'node:test';
import assert from 'node:assert/strict';
import { rankMatch } from './search.ts';

test('rankMatch orders exact > prefix > word prefix > contains > extra', () => {
  assert.equal(rankMatch('X', 'https://x.com', 'x'), 0);
  assert.equal(rankMatch('Xray', '', 'x'), 1);
  assert.equal(rankMatch('Smart STRM', '', 'strm'), 2);
  assert.equal(rankMatch('GitHub', '', 'hub'), 3);
  assert.equal(rankMatch('Emby', 'media server', 'media'), 4);
  assert.equal(rankMatch('Emby', 'https://emby.example.com', 'x'), -1);
  assert.equal(rankMatch('Nginx', 'proxy', 'x'), 3);
  assert.equal(rankMatch('监控', '服务器监控面板', '监控'), 0);
  assert.equal(rankMatch('节点监控', '', '监控'), 3);
});
