import { test } from 'node:test';
import assert from 'node:assert/strict';
import { parseDirectUrl, parsePrefixQuery, rankMatch } from './search.ts';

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

test('parsePrefixQuery switches provider on @prefix', () => {
  const gh = parsePrefixQuery('@gh nook', 'google');
  assert.equal(gh.hasPrefix, true);
  assert.equal(gh.provider.id, 'github');
  assert.equal(gh.query, 'nook');

  const plain = parsePrefixQuery('emby', 'bing');
  assert.equal(plain.hasPrefix, false);
  assert.equal(plain.provider.id, 'bing');
  assert.equal(plain.query, 'emby');
});

test('parseDirectUrl handles URLs, IPs, and rejects plain text', () => {
  assert.equal(parseDirectUrl('https://example.com'), 'https://example.com/');
  assert.equal(parseDirectUrl('192.168.1.10:8080'), 'http://192.168.1.10:8080');
  assert.equal(parseDirectUrl('home.nas'), 'http://home.nas');
  assert.equal(parseDirectUrl('hello world'), null);
});
