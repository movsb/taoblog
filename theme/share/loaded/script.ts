// 按一级子元素的完整边界折叠长碎念。
document.addEventListener('DOMContentLoaded', () => {
	document.querySelectorAll<HTMLElement>('[data-tweet]').forEach((article: HTMLElement) => {
		const toggle = article.querySelector<HTMLElement>('[data-tweet-toggle]')!;
		const id = toggle?.getAttribute('aria-controls');
		const content = id && (document.getElementById(id) as HTMLElement);
		if (!content || !article.contains(content)) return;
		let expanded = false;
		// 仅初始化时计算，避免移动端工具栏伸缩触发重新折叠。
		const children = Array.from(content.children) as HTMLElement[];
		const top = content.getBoundingClientRect().top;
		const limit = document.documentElement.clientHeight * .7;
		// 用实际位置累计高度，包含段落之间折叠后的 margin。
		const cutoff = children.findIndex((child: HTMLElement) => {
			if (!child.getClientRects().length) { return false; }
			return child.getBoundingClientRect().bottom - top > limit;
		});
		const remaining = cutoff < 0 ? [] : children.slice(cutoff);
		toggle.hidden = cutoff < 0;
		const update = () => {
			remaining.forEach((child: HTMLElement) => child.classList.toggle('tweet-overflow', !expanded));
			toggle.setAttribute('aria-expanded', String(expanded));
			toggle.textContent = expanded ? '收起' : '展开剩余内容';
		};
		toggle.addEventListener('click', (event: Event) => {
			event.preventDefault();
			expanded = !expanded;
			update();
			if (!expanded && article.getBoundingClientRect().top < 0) {
				article.scrollIntoView({ block: 'start' });
			}
		});
		update();
	});
}, {once: true});

// 自动更新时间相对时间。
(function() {

function all() {
	let times = document.querySelectorAll<HTMLElement>('time[data-unix]');
	let stamps = Array.from(times).map((t: HTMLElement) => ({
		unix: parseInt((t.dataset.unix)!),
		timezone: t.dataset.timezone,
	}));
	let latest = 0;
	stamps.forEach((t: { unix: number; timezone: any; }) => { if (t.unix > latest) latest = t.unix; });
	return { times, stamps, latest };
}

async function format(stamps: any) {
	let path = '/v3/utils/time/format';
	let formatted = undefined;
	const timezone = TimeWithZone.getTimezone();
	try {
		let rsp: any = await fetch(path, {
			method: 'POST',
			body: JSON.stringify({
				times: stamps,
				device: timezone,
			}),
		});
		if (!rsp.ok) {
			console.log(rsp.statusText);
			return;
		}
		rsp = await rsp.json();
		formatted = rsp.formatted;
	} catch (e: any) { console.log(e); return }
	if (!formatted) { return; }
	return formatted;
}

let update = async function() {
	let { times, stamps, latest } = all();
	if (!times.length) { return; }
	let formatted = await format(stamps);
	if (!formatted) { return; }
	times.forEach((t: HTMLElement, i: number) => {
		const f = formatted[i];
		t.innerText = f.friendly;
		let title = `服务器时间：${f.server}`;
		if (f.device && f.device != f.server) {
			title = `${title}\n浏览器时间：${f.device}`;
		}
		if (f.original && f.original != f.server) {
			title = `${title}\n评论者时间：${f.original}`;
		}
		t.title = title;
	});
	let current =  Math.floor(new Date().getTime()/1000);
	let diff = current - latest;
	setTimeout(update, diff<60 ? 10000 : 60000)
}

setTimeout(update, 3000);

})();

// 不知道为什么 Firefox On iOS 会会长数字解析成电话号码，但是 Safari 并不会。
// 按照网上所有人说的添加 `<meta name="format-detection" content="telephone=no">` 也无济于事。
// 草草草🌿️🌿️🌿️！！！
//
// 原始HTML是没有这些a的，不知道浏览器是什么时候悄悄增加的。
// 出现过页面加载完成但是没有被替换的情况，所以延迟1秒再替换。
document.addEventListener('DOMContentLoaded', () => {
	setTimeout(()=>{
		document.querySelectorAll<HTMLAnchorElement>('a[x-apple-data-detectors]').forEach((a: HTMLElement) => {
			a.replaceWith(a.textContent);
		});
	}, 1000);
}, {once: true});
