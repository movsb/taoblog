/**
 *
 * @param {Response} rsp
 */
async function decodeAPIError(rsp: Response) {
	let exception: any = await rsp.text();
	try { exception = JSON.parse(exception); }
	catch {}
	const message = typeof exception?.message === 'string' ? exception.message
		: typeof exception === 'string' ? exception : '';
	return new Error(
		message.trim() || `HTTP ${rsp.status}${rsp.statusText ? ' ' + rsp.statusText : ''}`,
		{ cause: rsp },
	);
}

/**
 * 尝试解析 JSON 响应，如果失败则抛出异常。
 * 会自动判断响应是否 ok。
 * @param {Response} rsp
 */
async function decodeResponse(rsp: Response) {
	if(!rsp.ok) {
		throw await decodeAPIError(rsp);
	}
	return rsp.json();
}
