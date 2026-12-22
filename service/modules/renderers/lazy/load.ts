// 视频元素没有 lazy 加载，自动 video.load() 在包含多篇文章的页面上体验不好（大量加载）。
// 这里用观察者模式监测视频元素的位置手动触发加载。
TaoBlog.contentInitializers.push((root: any) => {
	const videos = root.querySelectorAll('video');
	if (videos.length <= 0) return;

	const observer = new IntersectionObserver((events: IntersectionObserverEntry[])=> {
		events.forEach((event: IntersectionObserverEntry)=>{
			/** @type {HTMLVideoElement} */
			const video = (event.target as HTMLElement) as HTMLVideoElement;
			if (event.isIntersecting) {
				observer.unobserve(video);

				// play() 已经开始（包括等待数据时）或首帧已就绪，不再干预。
				if (!video.paused || video.readyState >= HTMLMediaElement.HAVE_CURRENT_DATA) {
					return;
				}

				// 保持 auto，避免 loadeddata 后降回 metadata 又丢弃首帧。
				video.preload = 'auto';

				// 部分浏览器在 IDLE 时仅修改 preload 不会继续加载首帧。
				// 再次确认未开始播放，避免中断实况照片等待中的 play()。
				if (video.paused && video.readyState < HTMLMediaElement.HAVE_CURRENT_DATA &&
					(video.networkState === HTMLMediaElement.NETWORK_EMPTY ||
						video.networkState === HTMLMediaElement.NETWORK_IDLE)) {
					video.load();
				}
			}
		});
	});

	videos.forEach((v: any) => {
		observer.observe(v);
	});
	return () => observer.disconnect();
});
