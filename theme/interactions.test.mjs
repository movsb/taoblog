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
			document: {addEventListener: onReady, querySelector: () => null, querySelectorAll: selector => selector.startsWith('form') ? [input] : []},
		});
		assert.equal(input.value, value);
		assert.equal(focused, focus && value !== '原值');
	}
});

test('搜索菜单只拦截普通点击，无关键词也能打开对话框', () => {
	let click;
	let opened = 0;
	let injected = 0;
	const handlers = {};
	const listen = (event, fn) => handlers[event] = fn;
	const input = {value: '', select() {}, addEventListener: listen};
	const form = {elements: {q: input}, addEventListener: listen};
	const results = {replaceChildren() {}};
	const dialog = {
		showModal() { opened++; },
		querySelector: selector => selector.startsWith('form') ? form : results,
		addEventListener: listen,
	};
	let timer;
	const requests = [];
	load('./share/search/script.js', {
		URLSearchParams, AbortController, location: {search: ''},
		setTimeout(fn, ms) { assert.equal(ms, 1000); timer = fn; },
		clearTimeout() { timer = null; },
		fetch(url, {signal}) {
			requests.push({url, signal});
			return new Promise(() => {});
		},
		document: {
			addEventListener: onReady,
			createElement: tag => tag === 'template' ? {content: {firstElementChild: dialog}} : {},
			body: {append() { injected++; }},
			querySelectorAll: selector => selector === '[data-search-nav] a[href="/search"]'
				? [{setAttribute() {}, addEventListener(event, fn) { assert.equal(event, 'click'); click = fn; }}]
				: [],
		},
	});
	click({button: 0, metaKey: true});
	click({button: 1});
	assert.equal(opened, 0);
	assert.equal(injected, 0);
	let prevented = false;
	click({button: 0, preventDefault() { prevented = true; }});
	assert.equal(prevented, true);
	assert.equal(opened, 1);
	click({button: 0, preventDefault() {}});
	assert.equal(injected, 1);
	input.value = 'go';
	handlers.input({isComposing: true});
	assert.equal(timer, null);
	handlers.compositionend({});
	timer();
	assert.equal(requests[0].url, '/v3/search/posts?search=go');
	input.value = 'go test';
	handlers.input({});
	assert.equal(requests[0].signal.aborted, true);
	handlers.submit({preventDefault() {}});
	assert.equal(timer, null);
	assert.equal(requests[1].url, '/v3/search/posts?search=go+test');
	handlers.close();
	assert.equal(requests[1].signal.aborted, true);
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
		load('./share/auth/login.js', {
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

test('前台任务更新无需后台文章 API，保留文章和评论请求格式', async () => {
	const requests = [];
	const context = {
		document: {addEventListener() {}},
		async fetch(url, options) {
			requests.push([url, JSON.parse(options.body)]);
			return {ok: true, json: async () => ({modification_time: 123})};
		},
	};
	load('../service/modules/renderers/task_list/script.js', context);
	for (const isPost of [true, false]) {
		const result = await context.checkTaskListItems(10, isPost, 100, [2], [3]);
		assert.equal(result.modification_time, 123);
	}
	assert.deepEqual(requests, [
		['/v3/posts/10/tasks:check', {modification_time: 100, checks: [2], unchecks: [3]}],
		['/v3/comments/10/tasks:check', {modification_time: 100, checks: [2], unchecks: [3]}],
	]);
	assert.equal(context.PostManagementAPI, undefined);
});
