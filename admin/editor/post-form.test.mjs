import assert from 'node:assert/strict';
import test from 'node:test';

globalThis.HTMLElement = class {};
globalThis.customElements = { define() {} };
const { PostFormUI } = await import('./post-form.mjs');

function deferred() {
	let resolve, reject;
	const promise = new Promise((yes, no) => { resolve = yes; reject = no; });
	return { promise, resolve, reject };
}

function form() {
	globalThis.TaoBlog = { post_id: 1, posts: { 1: { source_type: 'markdown', modified: 100 } } };
	globalThis.window = { location: '' };
	const ui = Object.create(PostFormUI.prototype);
	Object.assign(ui, {
		_form: { inert: false }, _previewRequestID: 0, _sourceVersion: 0,
		_draftStatus: { hidden: true }, _savingPost: false,
		_setContentChanged() {},
	});
	Object.defineProperty(ui, 'source', { value: '# latest' });
	return ui;
}

test('save proceeds while a preview and draft request remain pending', async () => {
	const ui = form();
	const preview = deferred();
	globalThis.PostManagementAPI = { previewPost: () => preview.promise };
	ui._draftRequests = ui.updatePreview(ui.source, true);
	let updated = false;
	ui._updatePost = async () => { updated = true; };
	const save = ui._handleSubmit({ disabled: false });
	assert.equal(updated, true);
	await save;
	assert.equal(window.location, '/1/');
	ui.setPreview = () => assert.fail('stale preview must not render after save');
	preview.resolve({ html: 'old preview' });
	await ui._draftRequests;
});

test('failed save restores editing without waiting for preview; late preview errors stay ignored', async () => {
	const ui = form();
	const preview = deferred();
	globalThis.PostManagementAPI = { previewPost: () => preview.promise };
	ui._draftRequests = ui.updatePreview(ui.source, true);
	ui._updatePost = async () => { throw new Error('save failed'); };
	let error;
	globalThis.alert = message => { error = message; };
	const button = { disabled: false };
	await ui._handleSubmit(button);
	assert.match(error, /save failed/);
	assert.equal(button.disabled, false);
	assert.equal(ui._form.inert, false);
	assert.equal(ui._savingPost, false);
	ui.setPreview = () => assert.fail('stale error must not render');
	preview.reject(new Error('late preview failure'));
	await ui._draftRequests;
	assert.equal(ui._draftStatus.hidden, true);
});

test('preview requests do not start during an explicit save', async () => {
	const ui = form();
	ui._savingPost = true;
	globalThis.PostManagementAPI = { previewPost: () => assert.fail('unexpected preview request') };
	await ui.updatePreview(ui.source, true);
});

function notebook() {
	const ui = form();
	TaoBlog.notebook = true;
	TaoBlog.posts[1].id = 1;
	ui._contentChanged = true;
	ui._setContentChanged = changed => { ui._contentChanged = changed; };
	globalThis.TimeWithZone = { getTimezone: () => 'UTC' };
	globalThis.CustomEvent = class { constructor(type, options) { this.type = type; this.detail = options.detail; } };
	globalThis.document = { dispatchEvent() {}, querySelector: () => ({ textContent: '' }) };
	return ui;
}

test('notebook saves original source and retains visibility and category', async () => {
	const ui = notebook();
	const pending = deferred();
	globalThis.fetch = async (url, options) => {
		assert.equal(url, '/v3/posts/1');
		const body = JSON.parse(options.body);
		assert.equal(body.post.source, ui.source);
		assert.equal(body.post.modified, 100);
		assert.equal(body.update_mask, 'source,sourceType,modifiedTimezone');
		assert.equal('status' in body.post, false);
		assert.equal('category' in body.post, false);
		return pending.promise;
	};
	const saving = ui.flushNotebook();
	await Promise.resolve();
	assert.equal(ui._contentChanged, true);
	pending.resolve({ ok: true, json: async () => ({ modified: 101, title: 'latest' }) });
	assert.equal(await saving, true);
	assert.equal(TaoBlog.posts[1].modified, 101);
	assert.equal(window.location, '');
});

test('notebook serializes saves, updates version and keeps newer input dirty', async () => {
	const ui = notebook();
	const first = deferred();
	let calls = 0;
	globalThis.fetch = async (url, options) => {
		const body = JSON.parse(options.body);
		calls++;
		if (calls === 1) { return first.promise; }
		assert.equal(body.post.modified, 101);
		return { ok: true, json: async () => ({ modified: 102 }) };
	};
	const saving = ui.flushNotebook();
	await Promise.resolve();
	ui._sourceVersion++;
	first.resolve({ ok: true, json: async () => ({ modified: 101 }) });
	assert.equal(await saving, false);
	assert.equal(await ui.flushNotebook(), true);
	assert.equal(calls, 2);
});

test('notebook retains unsaved input on failure and permits retry', async () => {
	const ui = notebook();
	globalThis.fetch = async () => ({ ok: false, text: async () => 'version conflict' });
	assert.equal(await ui.flushNotebook(), false);
	assert.equal(ui._contentChanged, true);
	assert.equal(ui._draftStatus.hidden, false);
	assert.equal(ui._draftStatus.textContent, '自动保存失败：version conflict');
	globalThis.fetch = async () => ({ ok: false, text: async () => JSON.stringify({ code: 3, message: '文章必须要有标题。', details: [] }) });
	assert.equal(await ui.flushNotebook(), false);
	assert.equal(ui._draftStatus.textContent, '自动保存失败：文章必须要有标题。');
	globalThis.fetch = async () => ({ ok: true, json: async () => ({ modified: 101 }) });
	assert.equal(await ui.flushNotebook(), true);
	assert.equal(ui._draftStatus.hidden, true);
});

for (const mode of ['TinyMDE', 'textarea']) {
	test(`${mode} waits for confirmed IME input before autosave and preview`, async t => {
		t.mock.timers.enable({ apis: ['setTimeout'] });
		globalThis.TaoBlog = { notebook: false };
		const ui = Object.create(PostFormUI.prototype);
		const textarea = new EventTarget();
		textarea.value = '# Initial';
		Object.defineProperty(ui, 'elemSource', { value: textarea });
		ui._editorContainer = new EventTarget();
		ui._draftDialog = { open: false };
		ui._sourceVersion = 0;
		ui._previewRequestID = 0;
		ui.editor = mode === 'TinyMDE' ? new EventTarget() : null;
		const change = () => (ui.editor || textarea).dispatchEvent(new Event(ui.editor ? 'change' : 'input'));
		const updates = [];
		ui.sourceChanged(content => updates.push(content));
		textarea.value = '# Before composition';
		change();
		ui._editorContainer.dispatchEvent(new Event('compositionstart'));
		textarea.value = '# 拼';
		change();
		t.mock.timers.tick(2000);
		assert.deepEqual(updates, []);
		textarea.value = '# 拼音确认';
		ui._editorContainer.dispatchEvent(new Event('compositionend'));
		await Promise.resolve();
		change();
		t.mock.timers.tick(mode === 'TinyMDE' ? 1500 : 500);
		assert.deepEqual(updates, ['# 拼音确认']);
	});
}

test('IME composition blocks explicit flush and preview requests', async () => {
	const ui = notebook();
	ui._isComposing = true;
	globalThis.fetch = () => assert.fail('must not save provisional input');
	globalThis.PostManagementAPI = { previewPost: () => assert.fail('must not preview provisional input') };
	assert.equal(await ui.flushNotebook(), false);
	await ui.updatePreview(ui.source, true);
});

test('notebook requires at least one visible editing or preview pane', () => {
	const ui = Object.create(PostFormUI.prototype);
	ui._editorContainer = { style: {} };
	Object.defineProperty(ui, 'checkBoxTogglePreview', { value: { checked: true } });
	let preview;
	let previews = 0;
	ui.showPreview = value => { preview = value; previews++; };
	assert.equal(ui.setNotebookViews(false, true), true);
	assert.equal(ui._editorContainer.style.display, 'none');
	assert.equal(preview, true);
	assert.equal(ui.setNotebookViews(false, true), true);
	assert.equal(previews, 1);
	assert.equal(ui.setNotebookViews(false, false), false);
	assert.deepEqual(ui._notebookViews, { editor: false, preview: true });
	assert.equal(ui.setNotebookViews(true, false), true);
	assert.equal(ui._editorContainer.style.display, '');
	assert.equal(preview, false);
});

test('preview-only notebook renders all media and restores editor preferences', async () => {
	const ui = notebook();
	const inputs = ['video', 'iframe', 'mxl'].map(kind => ({ dataset: { previewRender: kind }, checked: false, disabled: false }));
	ui._form.querySelectorAll = () => inputs;
	ui._previewRendering = { render_video: false, render_iframe: true, render_mxl: false };
	ui._editorContainer = { style: {} };
	Object.defineProperty(ui, 'checkBoxTogglePreview', { value: { checked: true } });
	ui.showPreview = () => {};
	ui.setPreview = () => {};
	let options;
	globalThis.PostManagementAPI = { previewPost: async (...args) => {
		options = args[6];
		return { html: '' };
	} };
	ui.setNotebookViews(false, true);
	assert.ok(inputs.every(input => input.disabled && input.checked));
	await ui.updatePreview(ui.source);
	assert.deepEqual(options, { render_video: true, render_iframe: true, render_mxl: true });
	ui.setNotebookViews(true, true);
	assert.ok(inputs.every(input => !input.disabled));
	assert.deepEqual(inputs.map(input => input.checked), [false, true, false]);
	await ui.updatePreview(ui.source);
	assert.deepEqual(options, ui._previewRendering);
});

test('preview inserts HTML before invoking registered content initializers', () => {
	const ui = form();
	const container = { style: {}, innerHTML: '', innerText: '' };
	Object.defineProperty(ui, 'elemPreviewContainer', { value: container });
	const events = [];
	TaoBlog.disposeContent = root => { assert.equal(root, container); events.push('dispose'); };
	TaoBlog.initializeContent = root => { assert.equal(root.innerHTML, '<p>Updated preview</p>'); events.push('initialize'); };
	ui.setPreview('<p>Updated preview</p>', true);
	assert.deepEqual(events, ['dispose', 'initialize']);
	ui.setPreview('Render error', false);
	assert.deepEqual(events, ['dispose', 'initialize', 'dispose']);
});
