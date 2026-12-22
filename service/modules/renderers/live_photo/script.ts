/**
 * 绑定实况照片的事件处理元素。
 * 独立出来的原因是 lightbox 那边也会用到。
 * @param {HTMLDivElement} livePhoto
 * @param {HTMLElement} element 桌面设备的鼠标悬停事件元素 或 移动设备的长按事件元素
 */
const livePhotoBindEvents = (livePhoto: HTMLDivElement, eventElement?: any) => {
	const container = livePhoto.querySelector<HTMLElement>('.container')!;
	// 对于 lightbox，可能为空。
	const icon = livePhoto.querySelector<HTMLElement>('.icon')!;
	const video = container.querySelector<HTMLVideoElement>('video')!;
	// const image = container.querySelector('img');
	const warning = livePhoto.querySelector<HTMLElement>('.warning')!;

	// TODO 优化：等图片可用的时候再把视频显示出来，测试出现
	// 过视频比图片先加载完成，导致 flicker。

	// 尽可能修复 Safari 无法播放的问题
	// if (/WebKit/.test(navigator.userAgent)) {
	// NOTE: 为了避免预加载，不应该提前 load。
	// video.load();
	// }

	// fix: 鼠标进入 → 开始加载 → 鼠标离开（加载成功前） → 加载失败。
	let within = false;

	/**
	 * @param {MouseEvent | TouchEvent | null} e
	 */
	const start = async (e: MouseEvent | TouchEvent) => {
		if(e) {
			e.stopPropagation();
			e.preventDefault();
		}

		within = true;

		try {
			video.currentTime = 0;
			await video.play();
			livePhoto.classList.add('zoom');
		}
		catch(e: any) {
			console.log(e);
			if (within && e instanceof DOMException) {
				if (['NotAllowedError','AbortError'].includes(e.name)) {
					warning.innerText = '浏览器未允许视频自动播放权限，无法播放实况照片。';
				} else if (['NotSupportedError'].includes(e.name)) {
					warning.innerText = '视频未加载完成或浏览器不支持播放此视频格式。';
				} else {
					warning.innerText = `其它错误：${e}`;
				}
				warning.classList.add('show');
			}
		}
	};

	const leave = () => {
		livePhoto.classList.remove('zoom');

		warning.classList.remove('show');
		// 小图的时候文字依然占用较大的空间，导致无法点击预览，把它置空。
		warning.textContent = '';

		// await play() 可能一直卡住不返回。
		// 在 pause 之前设置，如果  await play() 还没
		// 成功返回，就会进入异常处理。
		within = false;

		video.pause();
	};

	const isMobile = 'ontouchstart' in window;
	const elem = eventElement ?? icon;
	if(elem) {
		if(isMobile) {
			elem.addEventListener('touchstart',  start);
			elem.addEventListener('touchend',    leave);
			elem.addEventListener('touchcancel', leave);
		} else {
			elem.addEventListener('mouseenter',   start);
			elem.addEventListener('mouseleave',   leave);
		}
	} else {
		livePhoto.__start = start;
		livePhoto.__leave = leave;
	}

	video.addEventListener('ended', () => {
		livePhoto.classList.remove('zoom');
	});
};

TaoBlog.contentInitializers.push((root: any) => {
	TaoBlog.contentNodes(root, '.live-photo:not(.clone)', 'live-photos').forEach((p: any) => livePhotoBindEvents(p));
});
