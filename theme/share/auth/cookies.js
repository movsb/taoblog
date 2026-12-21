/**
 * @typedef {{}} TaoBlog
 */

__TaoBlog.prototype.parseCookies = function() {
	const entries = [];
	for (const part of document.cookie.split(';')) {
		const cookie = part.trim();
		const separator = cookie.indexOf('=');
		if (separator <= 0) { continue; }
		try {
			entries.push([
				decodeURIComponent(cookie.slice(0, separator)),
				decodeURIComponent(cookie.slice(separator + 1)),
			]);
		} catch {
			// 单个 Cookie 编码异常时，仍继续解析其他 Cookie。
		}
	}
	return Object.fromEntries(entries);
}
__TaoBlog.prototype.getUserID = function() {
	const id = Number(TaoBlog.parseCookies()['taoblog.user_id'] || 0);
	return Number.isSafeInteger(id) && id > 0 ? id : 0;
};
__TaoBlog.prototype.getNickname = function() {
	return TaoBlog.parseCookies()['taoblog.nickname'] || '';
};

if (TaoBlog.getUserID() > 0) {
	document.addEventListener('DOMContentLoaded', ()=>{
		document.body.classList.add('signed-in');
	}, {once: true});
}
