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
