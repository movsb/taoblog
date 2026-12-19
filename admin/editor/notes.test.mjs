import assert from 'node:assert/strict';
import test from 'node:test';
import { internalNoteID } from './notes.mjs';

test('internal article links resolve to notebook tabs without capturing external or asset links', () => {
	const base = 'http://localhost:32100/admin/notes?id=1';
	const notes = [{ id: 1 }, { id: 2, slug: 'hello' }, { id: 3, link: '/journal/entry/' }];
	for (const [href, id] of [['/2/', 2], ['/hello/', 2], ['/journal/entry/#heading', 3], ['/admin/notes?id=1', 1]]) {
		assert.equal(internalNoteID(href, base, notes), id);
	}
	assert.equal(internalNoteID('http://localhost:49605/926/', 'http://localhost:49605/admin/notes', []), 926);
	for (const href of ['https://example.com/2/', '/2/image.png', '/admin/profile']) {
		assert.equal(internalNoteID(href, base, notes), null);
	}
});
