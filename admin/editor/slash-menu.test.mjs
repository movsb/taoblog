import assert from 'node:assert/strict';
import test from 'node:test';
import { SlashMenu, slashContext, menuPosition } from './slash-menu.mjs';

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

function touchMenu(source = '/') {
	const menu = Object.create(SlashMenu.prototype);
	menu.context = { start: 0, end: 1, query: '', source: '/' };
	menu.textarea = {
		value: source,
		setRangeText(value, start, end) {
			this.value = this.value.slice(0, start) + value + this.value.slice(end);
		},
		dispatchEvent() {},
	};
	menu.input = { focus() { this.focused = true; } };
	menu.visibleCommands = [{ insert: () => '- [ ] ' }];
	menu.selection = () => null; // Touch browsers can lose the live selection.
	menu.close = () => { menu.context = null; menu._menuPointer = null; };
	const button = new EventTarget();
	button.setPointerCapture = () => {};
	button.getBoundingClientRect = () => ({ left: 0, top: 0, right: 100, bottom: 40 });
	menu.bindCommand(button, 0);
	return { menu, button };
}

function pointer(button, type, overrides = {}) {
	const event = Object.assign(new Event(type, { cancelable: true }), {
		button: 0, isPrimary: true, pointerId: 1, clientX: 20, clientY: 20, ...overrides,
	});
	button.dispatchEvent(event);
	return event;
}

function click(button, detail = 1) {
	const event = Object.assign(new Event('click', { cancelable: true }), { detail });
	button.dispatchEvent(event);
	return event;
}

test('touch keeps menu until release, consumes click and restores editor focus', () => {
	const { menu, button } = touchMenu();
	assert.equal(pointer(button, 'pointerdown').defaultPrevented, true);
	assert.equal(menu.textarea.value, '/');
	assert.ok(menu.context);
	pointer(button, 'pointerup');
	assert.equal(menu.textarea.value, '/');
	assert.ok(menu.context); // The menu must receive the click before it disappears.
	assert.equal(click(button).defaultPrevented, true);
	assert.equal(menu.textarea.value, '- [ ] ');
	assert.equal(menu.input.focused, true);
	click(button);
	assert.equal(menu.textarea.value, '- [ ] ');
});

test('dragging away and back or releasing outside does not insert', () => {
	for (const outside of [false, true]) {
		const { menu, button } = touchMenu();
		pointer(button, 'pointerdown');
		pointer(button, 'pointermove', { clientX: 120 });
		pointer(button, 'pointerup', { clientX: outside ? 120 : 20 });
		click(button);
		assert.equal(menu.textarea.value, '/');
	}
});

test('cancelled touches and changed source do not insert', () => {
	const { menu, button } = touchMenu();
	pointer(button, 'pointerdown');
	pointer(button, 'pointercancel');
	click(button);
	assert.equal(menu.textarea.value, '/');
	const changed = touchMenu('/changed');
	pointer(changed.button, 'pointerdown');
	pointer(changed.button, 'pointerup');
	click(changed.button);
	assert.equal(changed.menu.textarea.value, '/changed');
});

test('assistive activation without a pointer still inserts', () => {
	const { menu, button } = touchMenu();
	click(button, 0);
	assert.equal(menu.textarea.value, '- [ ] ');
});

test('menu flips above the caret at the bottom of the keyboard viewport', () => {
	const position = menuPosition(
		{ left: 300, top: 350, bottom: 370 },
		{ width: 200, height: 90 },
		{ left: 0, top: 100, width: 390, height: 300 },
	);
	assert.deepEqual(position, { left: 182, top: 252 });
});

test('menu stays below the caret when space is available', () => {
	assert.deepEqual(menuPosition(
		{ left: 30, top: 100, bottom: 120 },
		{ width: 200, height: 90 },
		{ left: 0, top: 0, width: 390, height: 844 },
	), { left: 30, top: 128 });
});

test('menu remains within a panned visual viewport', () => {
	assert.deepEqual(menuPosition(
		{ left: 0, top: 110, bottom: 130 },
		{ width: 200, height: 90 },
		{ left: 20, top: 100, width: 390, height: 150 },
	), { left: 28, top: 138 });
});
