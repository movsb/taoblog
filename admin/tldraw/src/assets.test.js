import { expect, test } from 'bun:test';
import { existsSync, readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { getLocalAssetUrls } from './assets.js';

test('all official asset URLs resolve to generated local files under a custom admin prefix', () => {
	const urls = getLocalAssetUrls('https://example.test/manage/blog/tldraw.min.js?v=5');
	const base = 'https://example.test/manage/blog/tldraw-assets/';
	const files = new Set();
	for (const group of Object.values(urls)) {
		for (const url of Object.values(group)) {
			expect(url.startsWith(base)).toBe(true);
			const relative = new URL(url).pathname.slice(new URL(base).pathname.length);
			const file = fileURLToPath(new URL(`../../statics/tldraw-assets/${relative}`, import.meta.url));
			expect(existsSync(file)).toBe(true);
			if (url.includes('#')) {
				expect(readFileSync(file, 'utf8')).toContain(`id="${new URL(url).hash.slice(1)}"`);
			}
			files.add(relative);
		}
	}
	expect(Object.keys(urls.fonts).length).toBeGreaterThan(0);
	expect(Object.keys(urls.translations).length).toBeGreaterThan(50);
	expect(Object.keys(urls.embedIcons).length).toBeGreaterThan(0);
	expect(files.size).toBeGreaterThan(80);
});
