import { test } from 'node:test';
import assert from 'node:assert/strict';
import { applyPrefsToDocument, DEFAULT_PREFS, resolveWallpaperUrl } from './prefs.ts';
import { normalizeTheme } from './themes.ts';

function withWallpaperStyle(run: (getValue: () => string) => void): void {
  const originalDocument = Object.getOwnPropertyDescriptor(globalThis, 'document');
  let wallpaper = '';
  Object.defineProperty(globalThis, 'document', {
    configurable: true,
    value: {
      documentElement: {
        removeAttribute() {},
        setAttribute() {},
        style: {
          setProperty(_name: string, value: string) {
            wallpaper = value;
          },
        },
      },
    },
  });
  try {
    run(() => wallpaper);
  } finally {
    if (originalDocument) {
      Object.defineProperty(globalThis, 'document', originalDocument);
    } else {
      Reflect.deleteProperty(globalThis, 'document');
    }
  }
}

test('normalizeTheme maps legacy aliases and rejects unknown values', () => {
  assert.equal(normalizeTheme('sunlit'), 'paper');
  assert.equal(normalizeTheme('obsidian'), 'sidebar');
  assert.equal(normalizeTheme('mountains-sea'), 'scenic');
  assert.equal(normalizeTheme('code'), 'code');
  assert.equal(normalizeTheme('does-not-exist'), 'paper');
  assert.equal(normalizeTheme(null), 'paper');
});

test('applyPrefsToDocument looks up URL-encoded wallpaper paths after decoding', () => {
  withWallpaperStyle((getWallpaper) => {
    applyPrefsToDocument(
      { ...DEFAULT_PREFS, scenicWallpaper: '/custom-wallpapers/%E4%B8%AD%E6%96%87%20%E5%A3%81%E7%BA%B8.jpg' },
      { '/custom-wallpapers/中文 壁纸.jpg': '123' },
    );
    assert.equal(
      getWallpaper(),
      "url('/custom-wallpapers/%E4%B8%AD%E6%96%87%20%E5%A3%81%E7%BA%B8.jpg?v=123')",
    );
  });
});

test('applyPrefsToDocument falls back to the original key for malformed URL encoding', () => {
  withWallpaperStyle((getWallpaper) => {
    applyPrefsToDocument(
      { ...DEFAULT_PREFS, scenicWallpaper: '/custom-wallpapers/bad%ZZ name.jpg' },
      { '/custom-wallpapers/bad%ZZ name.jpg': '456' },
    );
    assert.equal(getWallpaper(), "url('/custom-wallpapers/bad%ZZ name.jpg?v=456')");
  });
});

test('resolveWallpaperUrl versions local paths without duplicating query strings', () => {
  const versions = { '/custom-wallpapers/bg.webp': '999' };
  assert.equal(resolveWallpaperUrl('/custom-wallpapers/bg.webp', versions), '/custom-wallpapers/bg.webp?v=999');
  assert.equal(resolveWallpaperUrl('/custom-wallpapers/bg.webp?v=1', versions), '/custom-wallpapers/bg.webp?v=1');
  assert.equal(resolveWallpaperUrl('https://example.com/a.webp', versions), 'https://example.com/a.webp');
  assert.equal(resolveWallpaperUrl('', versions), '/wallpapers/auckland-sunny.webp');
});
