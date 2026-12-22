class WebAuthnAPI {
	constructor(){
		// 非 HTTPS 页面这个类没有被导出（localhost除外）。
		if(typeof PublicKeyCredential == 'undefined' && location.protocol == 'http:' && location.hostname != 'localhost') {
			throw new Error('只能在 HTTPS 安全连接下完成此操作。');
		}
	}

	async beginLogin(loginOptions: any) {
		let path = `/admin/login/webauthn/login:begin`;
		let rsp = await fetch(path, {
			method: 'POST',
			body: JSON.stringify(loginOptions || {}),
		});
		if (!rsp.ok) {
			throw new Error('开始登录失败：' + await rsp.text());
		}
		let options = await rsp.json();
		let challenge = options.publicKey.challenge;
		options.publicKey = PublicKeyCredential.parseRequestOptionsFromJSON(options.publicKey);
		return { options, challenge };
	}
	async finishLogin(options: any, challenge: any) {
		let path = `/admin/login/webauthn/login:finish?challenge=${challenge}`;
		let rsp = await fetch(path, {
			method: 'POST',
			body: JSON.stringify(options),
		});
		if (!rsp.ok) {
			throw new Error('结束登录失败：' + await rsp.text());
		}
	}
}

class WebAuthn {
	declare api: WebAuthnAPI;

	constructor() {
		this.api = new WebAuthnAPI();
	}

	async login(loginOptions?: any) {
		let { options, challenge } = await this.api.beginLogin(loginOptions);
		console.log('开始登录返回：', options);
		const rpId = options?.publicKey?.rpId;
		const hostname = location.hostname;
		if(rpId && hostname && rpId != hostname) {
			throw new Error(`站点配置的主页域名与当前访问域名不匹配。\n\n\t配置: ${rpId}\n\t当前: ${hostname}\n\n请使用普通的用户名和密码方式登录后，修改站点主页地址后再尝试操作。`);
		}
		let credential = await navigator.credentials.get(options);
		console.log('本地获取凭证：', credential);
		await this.api.finishLogin((credential as PublicKeyCredential).toJSON(), challenge);
		console.log('登录成功。');
	}
}
