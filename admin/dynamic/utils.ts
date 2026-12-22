/**
 *
 * @param {File} f
 * @returns {Promise<string>}
 */
async function readFileAsDataURL(f: File) {
	const r = new FileReader();
	return new Promise((resolve: (value: string | PromiseLike<string>) => void, reject: (reason?: any) => void) => {
		r.onload = () => {
			resolve(r.result as string);
		};
		r.onerror = () => {
			reject(r.error ?? new Error('文件读取失败。'));
		};
		r.onabort = () => {
			reject(new DOMException('文件读取已取消。', 'AbortError'));
		};
		r.readAsDataURL(f);
	});
}
