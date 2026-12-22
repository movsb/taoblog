// 只在完成通行密钥登录后返回 true。跳转、刷新等由调用方决定。
TaoBlog.login = async function(options) {
	try {
		await new WebAuthn().login(options);
		document.body.classList.add('signed-in');
		return true;
	} catch (error) {
		if (error instanceof DOMException && ['NotAllowedError', 'AbortError'].includes(error.name)) {
			console.log('已取消操作。');
		} else {
			alert(error);
		}
		return false;
	}
};

document.addEventListener('DOMContentLoaded', () => {
	document.querySelectorAll('[data-login-reload]').forEach(button => {
		button.addEventListener('click', async event => {
			event.preventDefault();
			if (await TaoBlog.login()) location.reload();
		});
	});
}, {once: true});
