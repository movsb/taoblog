import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import test from 'node:test';
import vm from 'node:vm';

function load(file, context) {
	const source = readFileSync(new URL(file, import.meta.url), 'utf8');
	vm.runInNewContext(source, context, {filename: file});
}

function onReady(event, callback) {
	assert.equal(event, 'DOMContentLoaded');
	callback();
}

test('搜索回填只在指定时聚焦，空查询保留输入值', () => {
	for (const [search, focus, value] of [['?q=冬+天', true, '冬 天'], ['?q=Go', false, 'Go'], ['?q=', true, '原值']]) {
		let focused = false;
		const input = {value: '原值', hasAttribute: name => name === 'data-search-focus' && focus, focus() { focused = true; }};
		load('./share/search/script.js', {
			URLSearchParams, location: {search},
			document: {addEventListener: onReady, querySelectorAll: () => [input]},
		});
		assert.equal(input.value, value);
		assert.equal(focused, focus && value !== '原值');
	}
});

test('归档同列切换方向，换列恢复升序，保留其余参数', () => {
	let click;
	const table = {addEventListener(event, callback) { click = callback; }};
	const location = {search: '?q=abc&sort=id.asc'};
	load('./share/loaded/archive.js', {
		URLSearchParams, location,
		document: {addEventListener: onReady, querySelectorAll: () => [table]},
	});
	for (const [sort, expected] of [['id', 'id.desc'], ['date', 'date.asc'], ['date', 'date.desc']]) {
		click({target: {closest: () => ({dataset: {sort}})}});
		assert.equal(location.search, 'q=abc&sort=' + expected);
	}
});

test('登录成功更新状态，取消不弹窗，其他错误提示且不刷新', async () => {
	for (const error of [null, new DOMException('', 'NotAllowedError'), new DOMException('', 'AbortError'), new Error('失败')]) {
		let click, reloads = 0, alerts = 0;
		const classes = new Set();
		const button = {addEventListener(event, callback) { click = callback; }};
		load('../admin/dynamic/login.js', {
			TaoBlog: {}, DOMException,
			WebAuthn: class { async login() { if (error) throw error; } },
			location: {reload() { reloads++; }},
			alert() { alerts++; },
			document: {addEventListener: onReady, querySelectorAll: () => [button], body: {classList: classes}},
		});
		await click({preventDefault() {}});
		assert.equal(classes.has('signed-in'), !error);
		assert.equal(reloads, error ? 0 : 1);
		assert.equal(alerts, error?.name === 'Error' ? 1 : 0);
	}
});

test('同步先预览，确认后才发出发布请求', async () => {
	const requests = [];
	const control = () => ({addEventListener(event, callback) { this.click = callback; }});
	const confirm = control();
	const action = {...control(), dataset: {twitterPostId: '10'}, closest: () => ({replaceChildren() {}})};
	const preview = {};
	const controls = {
		'[data-twitter-preview]': preview,
		'[data-twitter-media]': {replaceChildren() {}},
		'[data-twitter-error]': {},
		'[data-twitter-confirm]': confirm,
	};
	const dialog = {querySelector: key => controls[key], showModal() {}, close() {}};
	load('./share/twitter/script.js', {
		TaoBlog: {post_id: 10},
		document: {
			addEventListener: onReady, createElement: () => ({}),
			querySelector: key => key === 'dialog[data-twitter-dialog]' ? dialog : action,
		},
		async fetch(url, options) {
			requests.push([url, options?.method ?? 'GET']);
			return {ok: true, json: async () => ({text: '预览', url: '#result'})};
		},
	});
	await action.click({preventDefault() {}});
	assert.equal(preview.value, '预览');
	assert.deepEqual(requests, [['/v3/posts/10:previewForTwitter', 'GET']]);
	await confirm.click();
	assert.deepEqual(requests[1], ['/v3/posts/10:publishToTwitter', 'POST']);
});
