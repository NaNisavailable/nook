import { test } from 'node:test';
import assert from 'node:assert/strict';
import { detectNetworkModeForHost, resolveServiceUrl } from './network.ts';

test('home.nas entry is remote, private IP entry is lan', () => {
  assert.equal(detectNetworkModeForHost('home.nas'), 'remote');
  assert.equal(detectNetworkModeForHost('dsm.nas'), 'remote');
  assert.equal(detectNetworkModeForHost('nas.example.ts.net'), 'remote');
  assert.equal(detectNetworkModeForHost('192.168.31.168'), 'lan');
  assert.equal(detectNetworkModeForHost('10.0.0.5'), 'lan');
  assert.equal(detectNetworkModeForHost('172.17.0.1'), 'lan');
  assert.equal(detectNetworkModeForHost('172.32.0.1', 'remote'), 'remote');
  assert.equal(detectNetworkModeForHost('localhost'), 'lan');
  assert.equal(detectNetworkModeForHost('nas.local'), 'lan');
  assert.equal(detectNetworkModeForHost('dash.example.com'), 'remote');
});

test('resolveServiceUrl reports actual mode and fallback both ways', () => {
  const both = { name: 'a', url_lan: 'http://192.168.1.10', url_remote: 'https://a.example.com' };
  assert.deepEqual(resolveServiceUrl(both as never, 'remote'), {
    url: 'https://a.example.com', usedMode: 'remote', isFallback: false,
  });
  assert.deepEqual(resolveServiceUrl(both as never, 'lan'), {
    url: 'http://192.168.1.10', usedMode: 'lan', isFallback: false,
  });
  const lanOnly = { name: 'b', url_lan: 'http://192.168.1.11' };
  assert.deepEqual(resolveServiceUrl(lanOnly as never, 'remote'), {
    url: 'http://192.168.1.11', usedMode: 'lan', isFallback: true,
  });
  const remoteOnly = { name: 'c', url_remote: 'https://c.example.com' };
  assert.deepEqual(resolveServiceUrl(remoteOnly as never, 'lan'), {
    url: 'https://c.example.com', usedMode: 'remote', isFallback: true,
  });
});
