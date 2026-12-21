/**
 * 
 * @param {File} f 
 * @returns {Promise<string>}
 */
async function readFileAsDataURL(f) {
	const r = new FileReader();
	return new Promise((resolve, reject) => {
		r.onload = () => {
			resolve(r.result);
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
