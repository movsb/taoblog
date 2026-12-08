import assert from 'node:assert/strict';
import test from 'node:test';
import { slashContext } from './slash-menu.mjs';

test('slash commands replace only the trigger and query on the current line', () => {
	assert.deepEqual(slashContext('/', 1), { start: 0, end: 1, query: '' });
	assert.deepEqual(slashContext('正文\n\t/task', 9), { start: 4, end: 9, query: 'task' });
	assert.deepEqual(slashContext('/任务\n下一段', 3), { start: 0, end: 3, query: '任务' });
});

test('normal URLs, paths, inline slashes and nonempty suffixes stay untouched', () => {
	for (const source of ['https://example.com/', '/usr/bin', '正文 /', '/ 内容', '/task正文']) {
		const offset = source === '/task正文' ? 5 : source.length;
		assert.equal(slashContext(source, offset), null, source);
	}
	assert.equal(slashContext('', 0), null);
	assert.equal(slashContext('\n/', 0), null);
});
