const adminBaseURL = new URL(".", (document.currentScript as HTMLScriptElement).src);

// 页面重新激活后检查会话，确认失效时才提示登录。
let checkingSession = false;
let sessionCheckTimer: number | null = null;
function onPageActive() {
	if (sessionCheckTimer !== null) clearTimeout(sessionCheckTimer);
	sessionCheckTimer = null;
	const canCheck = () => document.visibilityState === 'visible'
		&& location.pathname.startsWith(adminBaseURL.pathname)
		&& !location.pathname.startsWith(new URL('login', adminBaseURL).pathname)
		&& !location.pathname.startsWith(new URL('logout', adminBaseURL).pathname);
	if (!canCheck() || checkingSession) { return; }

	// 触发得太快容易导致登录界面被频繁弹出，等页面稳定后再检查。
	sessionCheckTimer = setTimeout(async ()=>{
		sessionCheckTimer = null;
		if (!canCheck() || checkingSession) { return; }
		checkingSession = true;

		try {
			// 当前登录的用户ID，如果没有登录，则为0。
			const userID = TaoBlog.getUserID();
			const response = await fetch(new URL('session', adminBaseURL), { cache: 'no-store' });
			let badSession = response.status === 401;
			if (!badSession) {
				if (!response.ok) {
					throw new Error(`会话检查失败：HTTP ${response.status}`);
				}
				const session = await response.json();
				const serverUserID = session?.user_id;
				if (!Number.isSafeInteger(serverUserID) || serverUserID <= 0) {
					throw new Error('会话检查返回了无效的用户编号。');
				}
				badSession = userID === 0 || serverUserID !== userID;
			}

			// 请求期间可能切换了页面、标签页或登录用户，不使用过时的结果提示登录。
			if (!canCheck() || TaoBlog.getUserID() !== userID) { return; }
			if (badSession) {
				await TaoBlog.login({user_id: userID});
			}
		} catch (error: any) {
			// 网络、服务端或响应格式异常时，暂时无法验证登录状态。
			console.error('无法验证登录状态:', error);
		} finally {
			checkingSession = false;
		}
	}, 2000);
}
document.addEventListener('visibilitychange', onPageActive);
// window.addEventListener('focus', onPageActive);
window.addEventListener('pageshow', onPageActive);
