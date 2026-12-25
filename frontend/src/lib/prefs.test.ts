import { test } from 'node:test';
import assert from 'node:assert/strict';
import { normalizeTheme } from './themes.ts';

test('normalizeTheme maps legacy aliases and rejects unknown values', () => {
  assert.equal(normalizeTheme('sunlit'), 'paper');
  assert.equal(normalizeTheme('obsidian'), 'sidebar');
  assert.equal(normalizeTheme('mountains-sea'), 'scenic');
  assert.equal(normalizeTheme('code'), 'code');
  assert.equal(normalizeTheme('does-not-exist'), 'paper');
  assert.equal(normalizeTheme(null), 'paper');
});
