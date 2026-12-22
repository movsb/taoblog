type PreviewObject = HTMLImageElement | HTMLPictureElement | HTMLDivElement;
type LightBoxObject = PreviewObject & {
	_original?: PreviewObject;
	_clone?: LightBoxObject;
};

type LivePhotoElement = HTMLDivElement & {
	__start?: () => void;
	__leave?: () => void;
};

type ZoomState = {
	target: HTMLElement;
	scale: number;
	x: number;
	y: number;
};

type TouchPoint = { x: number; y: number; distance: number };
type TouchSample = { time: number; x: number; y: number };
type TouchState = TouchPoint & {
	count: number;
	scale: number;
	x0: number;
	y0: number;
	scroll: number;
	samples: TouchSample[];
};

type SafariGestureEvent = Event & { scale: number; clientX: number; clientY: number };


class LightBox {
	readonly root: HTMLDivElement;
	private readonly _events = new AbortController();
	private readonly _cancelResize: () => void;
	private readonly _keydownHandlerBound: (event: KeyboardEvent) => void;
	private _prevViewingLivePhoto: LivePhotoElement | null = null;
	private _zoom: ZoomState | null = null;
	private _touch: TouchState | null = null;
	private _gesture: { scale: number } | null = null;
	private _inertia: number | null = null;
	private _visibilityAnimation: Animation | null = null;
	private _zoomResetAnimation: Animation | null = null;
	private _closing = false;
	private _pageScrollLocked = false;
	private _suppressClick = false;

	constructor(objects: PreviewObject[]) {
		const div = document.createElement('div');
		div.innerHTML = `<div id="lightbox"></div>`;
		this.root = div.firstElementChild as HTMLDivElement;
		document.body.appendChild(this.root);

		objects.forEach((obj, index)  => {
			this._initSingle(obj, index);
		});

		let resizeDebouncer: ReturnType<typeof setTimeout> | null = null;
		window.addEventListener('resize', () => {
			if(resizeDebouncer !== null) clearTimeout(resizeDebouncer);
			resizeDebouncer = setTimeout(()=>{
				this._resetZoom();
				this._placeLivePhotos();
				resizeDebouncer = null;
			}, 500);
		}, { signal: this._events.signal });
		this._cancelResize = () => {
			if(resizeDebouncer !== null) clearTimeout(resizeDebouncer);
		};
		this._placeLivePhotos();
		this._initTouch();
		this._initTrackpad();
		this._initClicks();

		this._keydownHandlerBound = this._keydownHandler.bind(this);

		this.root.addEventListener('scrollend', () => {
			if(this._closing || this._touch || this._inertia != null) return;
			console.log('滚动结束');
			this._prevViewingLivePhoto?.__leave?.();
			const index = Math.round(this.root.scrollLeft / this._pageWidth());
			const item = this.root.children[index];
			if(item && item.classList?.contains('live-photo-wrapper')) {
				const live = item.querySelector<LivePhotoElement>('div.live-photo');
				live?.__start?.();
				this._prevViewingLivePhoto = live;
			}
		});
		this.root.addEventListener('scroll', () => {
			if(this._closing || this._touch || this._inertia != null || !this._zoom) return;
			const index = Math.round(this.root.scrollLeft / this._pageWidth());
			if(!this.root.children[index]?.contains(this._zoom.target)) this._resetZoom();
		});
	}

	destroy() {
		this.hide(false);
		this._events.abort();
		this._cancelResize();
		this.root.remove();
	}

	_initSingle(obj: PreviewObject, index: number) {
		let clone = obj.cloneNode(true) as LightBoxObject;

		const img = (clone.querySelector('img') ?? clone) as HTMLImageElement;

		// 不再使用 blur 类。
		img.classList.remove('blur');

		// 不再包含边框。
		img.classList.remove('border');

		// 移除封面效果。
		img.style.removeProperty('object-fit');
		img.style.removeProperty('aspect-ratio');
		img.style.removeProperty('width');

		// 移除模糊预览图。
		img.style.removeProperty('background-image');
		img.style.removeProperty('background-repeat');
		img.style.removeProperty('background-size');

		this._initMetadata(img.dataset.metadata, img);

		// 实况照片本身要宽高限制，不适于设置 100%，包一层。
		if(clone.classList.contains('live-photo')) {
			// 防止被 live photo js 把克隆的也处理了，因为执行顺序不确定。
			clone.classList.add('clone');

			const div = document.createElement('div');
			div.classList.add('live-photo-wrapper');
			div.appendChild(clone);

			// 预览的时候是全屏的，为了更醒目，把图标提出来。
			const icon = clone.querySelector<HTMLDivElement>('.icon')!;
			icon.remove();

			// 一定是在 DOMContentLoaded 里面执行的，执行时脚本已经执行完成，所以函数一定存在。
			// 不指定事件元素，此事会把事件方法绑定把元素本身上。
			livePhotoBindEvents(clone as LivePhotoElement, null);

			clone = div;
		}

		// 每页裁切放大的内容，避免挤入相邻图片或扩大滚动范围。
		const page = document.createElement('div');
		page.classList.add('lightbox-item');
		if(clone.classList.contains('live-photo-wrapper')) page.classList.add('live-photo-wrapper');
		page.appendChild(clone);
		this.root.appendChild(page);

		// 页面上的可点击对象（图片）。
		const clickable = obj instanceof HTMLImageElement ? obj : obj.querySelector('img')!;
		clickable.addEventListener('click', (e) => {
			this.view(index, clone);
			e.preventDefault();
			e.stopPropagation();
		}, { signal: this._events.signal });

		// 保存一下原始的图片，因为原始图片可能需要解密，但不想再解密一遍。
		clone._original = obj;
		(obj as LightBoxObject)._clone = clone;
	}

	view(index: number, obj: LightBoxObject) {
		this._resetZoom();
		// 如果发现原始链接变化了（解密了），优先使用原始链接。
		if(obj instanceof HTMLImageElement && obj.src != (obj._original as HTMLImageElement).src) {
			obj.src = (obj._original as HTMLImageElement).src;
			console.log('替换为解密后的地址', obj.src);
		} else if(obj instanceof HTMLPictureElement) {
			const img1 = obj.querySelector('img')!;
			const img2 = obj._original!.querySelector('img');
			if(img1 && img2 && img1.src != img2.src) {
				img1.src = img2.src;
				console.log('替换为解密后的地址', img1.src);
			}
		} else if(obj.querySelector<LivePhotoElement>('div.live-photo')) {
			const img1 = obj.querySelector('img')!;
			const vid1 = obj.querySelector('video');
			const img2 = obj._original!.querySelector('img');
			const vid2 = obj._original!.querySelector('video');
			if(img1 && img2 && img1.src != img2.src) {
				img1.src = img2.src;
				console.log('替换为解密后的地址', img1.src);
			}
			if(vid1 && vid2 && vid1.src != vid2.src) {
				vid1.src = vid2.src;
				console.log('替换为解密后的地址', vid1.src);
			}
		}

		console.log('viewing object:', index);
		document.documentElement.classList.add('lightbox-open');
		this._pageScrollLocked = true;
		this._closing = false;
		this._suppressClick = false;
		if(this.root.style.display !== 'flex') this.root.style.opacity = '0';
		this.root.style.display = 'flex';

		// 真实宽度可能是小数，通过 clientWidth 拿不到。
		// 这样会导致越往后滚的时候偏离越大，这里换用 getComputedStyle。
		this.root.scrollLeft = this._pageWidth() * index;

		this._fadeOpacity(1);

		if(obj.querySelector<LivePhotoElement>('div.live-photo')) {
			const live = obj.querySelector<LivePhotoElement>('div.live-photo');
			// 如果第一张是实况，可能没有滚动结束事件，不会自动播放。
			index == 0 && live?.__start?.();
			console.log('播放');
		}

		document.addEventListener('keydown', this._keydownHandlerBound, { signal: this._events.signal });
	}
	hide(animate = true) {
		if(this._closing && animate) return;
		this._closing = true;
		this._cancelInertia();
		this._touch = null;
		this._gesture = null;
		this.root.classList.remove('touching');
		document.removeEventListener('keydown', this._keydownHandlerBound);
		this._fadeOpacity(0, () => {
			// 淡出结束后才清理缩放和页面滚动锁，避免图片跳变或滚动条提前出现。
			this._resetZoom();
			this.root.style.display = 'none';
			if(this._pageScrollLocked) {
				document.documentElement.classList.remove('lightbox-open');
				this._pageScrollLocked = false;
			}
			this._closing = false;
		}, animate && this.root.style.display === 'flex');
	}

	_fadeOpacity(opacity: number, finish?: () => void, animate = true) {
		const from = animate ? parseFloat(getComputedStyle(this.root).opacity) : 0;
		this._visibilityAnimation?.cancel();
		this._visibilityAnimation = null;
		this.root.style.opacity = String(opacity);
		if(!animate || window.matchMedia?.('(prefers-reduced-motion: reduce)').matches) {
			finish?.();
			return;
		}
		const animation = this.root.animate([{ opacity: from }, { opacity }], { duration: 200, easing: 'ease-out' });
		this._visibilityAnimation = animation;
		animation.onfinish = () => {
			if(this._visibilityAnimation !== animation) return;
			this._visibilityAnimation = null;
			finish?.();
		};
	}

	_pageWidth() {
		return (parseFloat(getComputedStyle(this.root).width) || this.root.clientWidth) + 10;
	}

	_cancelZoomReset() {
		this._zoomResetAnimation?.cancel();
		this._zoomResetAnimation = null;
	}

	_resetZoom(animate = false) {
		this._cancelZoomReset();
		this._cancelInertia();
		if(this._zoom) {
			const target = this._zoom.target;
			const transform = target.style.transform;
			target.style.transform = '';
			if(animate && !window.matchMedia?.('(prefers-reduced-motion: reduce)').matches) {
				// 只在点击复原时播放动画，手势中的 transform 始终即时更新。
				const animation = target.animate([{ transform }, { transform: 'none' }], { duration: 240, easing: 'ease-out' });
				this._zoomResetAnimation = animation;
				animation.onfinish = () => {
					if(this._zoomResetAnimation === animation) this._zoomResetAnimation = null;
				};
			}
		}
		this._zoom = null;
		this._touch = null;
		this._gesture = null;
		this.root.classList.remove('touching');
	}

	_initClicks() {
		const options = { capture: true, signal: this._events.signal };
		this.root.addEventListener('click', e => {
			e.preventDefault();
			e.stopImmediatePropagation();
			if(this._closing) return;
			if(this._suppressClick) {
				this._suppressClick = false;
				return;
			}
			if(this._zoom && this._zoom.scale > 1) {
				this._resetZoom(true);
			} else {
				this.hide();
			}
		}, options);
	}

	_cancelInertia() {
		if(this._inertia != null) cancelAnimationFrame(this._inertia);
		this._inertia = null;
		if(!this._touch) this.root.classList.remove('touching');
	}

	_settleSlide() {
		const width = this._pageWidth();
		const index = Math.max(0, Math.min(this.root.children.length - 1, Math.round(this.root.scrollLeft / width)));
		this.root.classList.remove('touching');
		this.root.scrollTo({ left: index * width, behavior: 'smooth' });
	}

	_startInertia(vx: number, vy: number, pan: boolean) {
		// 速度单位为 px/ms，按实际帧间隔指数衰减，适配不同刷新率。
		const decayTime = 240;
		const width = this._pageWidth();
		const target = Math.max(0, Math.min(this.root.children.length - 1, Math.round((this.root.scrollLeft + vx * decayTime) / width))) * width;
		const initialScroll = this.root.scrollLeft;
		const slideDuration = Math.max(180, Math.min(480, 3 * Math.abs(target - initialScroll) / Math.max(Math.abs(vx), .5)));
		const started = performance.now();
		let previous = started;
		const frame = (now: number) => {
			const dt = now - previous;
			previous = now;
			const decay = Math.exp(-dt / decayTime);
			let moving;
			if(pan) {
				const zoom = this._zoom!;
				const x = zoom.x + vx * decayTime * (1 - decay);
				const y = zoom.y + vy * decayTime * (1 - decay);
				this._transformZoom(zoom.scale, x, y);
				vx = Math.abs(zoom.x - x) > .01 ? 0 : vx * decay;
				vy = Math.abs(zoom.y - y) > .01 ? 0 : vy * decay;
				moving = Math.hypot(vx, vy) > .02;
			} else {
				// 用起点和累计时间计算位置，避免逐帧取整后在终点附近停滞。
				// 有限时长的缓出曲线也避免指数衰减拖出很长的尾巴后再强制吸附。
				const progress = Math.min(1, (now - started) / slideDuration);
				this.root.scrollLeft = initialScroll + (target - initialScroll) * (1 - (1 - progress) ** 3);
				moving = progress < 1;
			}
			if(moving && now - started < 1600) {
				this._inertia = requestAnimationFrame(frame);
			} else {
				if(!pan) this.root.scrollLeft = target;
				this._inertia = null;
				this.root.classList.remove('touching');
			}
		};
		this._inertia = requestAnimationFrame(frame);
	}

	_currentZoom() {
		const index = Math.round(this.root.scrollLeft / this._pageWidth());
		const item = this.root.children[index];
		const target = item?.querySelector<LivePhotoElement>('div.live-photo') ?? item?.querySelector('img');
		if(!target) return null;
		if(this._zoom?.target !== target) {
			this._resetZoom();
			this._zoom = { target, scale: 1, x: 0, y: 0 };
		}
		return this._zoom;
	}

	_transformZoom(scale: number, x: number, y: number) {
		const zoom = this._zoom!, rect = this.root.getBoundingClientRect();
		zoom.scale = Math.max(1, Math.min(10, scale));
		const limitX = rect.width * (zoom.scale - 1) / 2;
		const limitY = rect.height * (zoom.scale - 1) / 2;
		zoom.x = Math.max(-limitX, Math.min(limitX, x));
		zoom.y = Math.max(-limitY, Math.min(limitY, y));
		zoom.target.style.transform = `translate(${zoom.x}px, ${zoom.y}px) scale(${zoom.scale})`;
	}

	_zoomAt(scale: number, x: number, y: number) {
		const zoom = this._currentZoom();
		if(!zoom) return;
		const rect = this.root.getBoundingClientRect();
		const ratio = Math.max(1, Math.min(10, scale)) / zoom.scale;
		this._transformZoom(scale,
			zoom.x * ratio + (x - rect.left - rect.width / 2) * (1 - ratio),
			zoom.y * ratio + (y - rect.top - rect.height / 2) * (1 - ratio));
	}

	_initTrackpad() {
		const options = { passive: false, signal: this._events.signal };
		this.root.addEventListener('wheel', e => {
			if(this._closing) { e.preventDefault(); return; }
			this._cancelZoomReset();
			this._cancelInertia();
			if(e.ctrlKey) {
				e.preventDefault();
				// Safari 可能同时派发 wheel 和 gesture；触屏也有独立的处理。
				if(this._gesture || this._touch) return;
				const zoom = this._currentZoom();
				if(!zoom) return;
				const unit = e.deltaMode === 1 ? 16 : e.deltaMode === 2 ? this.root.clientHeight : 1;
				this._zoomAt(zoom.scale * Math.exp(-e.deltaY * unit / 100), e.clientX, e.clientY);
			} else if(this._zoom && this._zoom.scale > 1) {
				e.preventDefault();
				const zoom = this._zoom!;
				const unit = e.deltaMode === 1 ? 16 : e.deltaMode === 2 ? this.root.clientHeight : 1;
				this._transformZoom(zoom.scale, zoom.x - e.deltaX * unit, zoom.y - e.deltaY * unit);
			}
		}, options);
		this.root.addEventListener('gesturestart', e => {
			e.preventDefault();
			if(this._closing || this._touch) return;
			this._cancelInertia();
			const zoom = this._currentZoom();
			if(zoom) this._gesture = { scale: zoom.scale };
		}, options);
		this.root.addEventListener('gesturechange', event => {
			const e = event as SafariGestureEvent;
			e.preventDefault();
			if(this._touch || !this._gesture) return;
			this._zoomAt(this._gesture.scale * e.scale, e.clientX, e.clientY);
		}, options);
		this.root.addEventListener('gestureend', e => {
			e.preventDefault();
			this._gesture = null;
		}, options);
	}

	_initTouch() {
		const options = { passive: false, signal: this._events.signal };
		const point = (touches: TouchList): TouchPoint => ({
			x: (touches[0].clientX + (touches[1]?.clientX ?? touches[0].clientX)) / 2,
			y: (touches[0].clientY + (touches[1]?.clientY ?? touches[0].clientY)) / 2,
			distance: touches.length > 1 ? Math.hypot(touches[1].clientX - touches[0].clientX, touches[1].clientY - touches[0].clientY) : 0,
		});
		const begin = (touches: TouchList) => {
			const p = point(touches);
			const pan = this._zoom!.scale > 1;
			const sample = { time: performance.now(), x: pan ? this._zoom!.x : this.root.scrollLeft, y: pan ? this._zoom!.y : 0 };
			this._touch = { ...p, count: touches.length, scale: this._zoom!.scale, x0: this._zoom!.x, y0: this._zoom!.y, scroll: this.root.scrollLeft, samples: [sample] };
		};
		this.root.addEventListener('touchstart', e => {
			if(this._closing) return;
			if(!this._touch) {
				const moving = this._inertia != null;
				this._cancelInertia();
				if(!this._currentZoom()) return;
				this._gesture = null;
				this._suppressClick = moving && this._zoom!.scale === 1;
				this.root.classList.add('touching');
			}
			if(e.touches.length > 1) {
				e.preventDefault();
				this._suppressClick = true;
			}
			begin(e.touches);
		}, options);
		this.root.addEventListener('touchmove', e => {
			if(!this._touch) return;
			e.preventDefault();
			const p = point(e.touches), start = this._touch, zoom = this._zoom!;
			if(e.touches.length !== start.count) { begin(e.touches); return; }
			const dx = p.x - start.x, dy = p.y - start.y;
			if(Math.hypot(dx, dy) > 5) {
				this._suppressClick = true;
			}
			if(e.touches.length > 1 || zoom.scale > 1) {
				const scale = start.distance ? Math.max(1, Math.min(10, start.scale * p.distance / start.distance)) : start.scale;
				const rect = this.root.getBoundingClientRect();
				const ratio = scale / start.scale;
				this._transformZoom(scale,
					start.x0 * ratio + dx + (start.x - rect.left - rect.width / 2) * (1 - ratio),
					start.y0 * ratio + dy + (start.y - rect.top - rect.height / 2) * (1 - ratio));
			} else {
				this.root.scrollLeft = Math.max(0, Math.min((this.root.children.length - 1) * this._pageWidth(), start.scroll - dx));
			}
			const pan = zoom.scale > 1;
			const samples = start.samples;
			const time = performance.now();
			samples.push({ time, x: pan ? zoom.x : this.root.scrollLeft, y: pan ? zoom.y : 0 });
			while(samples.length > 2 && samples[0].time < time - 80) samples.shift();
		}, options);
		const end = (e: TouchEvent) => {
			if(!this._touch) return;
			if(this._suppressClick && e.cancelable) e.preventDefault();
			if(e.type !== 'touchcancel' && e.touches.length) { begin(e.touches); return; }
			const start = this._touch, samples = start.samples;
			const first = samples[0], last = samples.at(-1)!;
			const elapsed = last.time - first.time;
			const coast = this._suppressClick && e.type !== 'touchcancel' && start.count === 1 && elapsed > 0 && performance.now() - last.time < 80;
			const vx = coast ? Math.max(-3, Math.min(3, (last.x - first.x) / elapsed)) : 0;
			const vy = coast ? Math.max(-3, Math.min(3, (last.y - first.y) / elapsed)) : 0;
			this._touch = null;
			if(Math.hypot(vx, vy) > .05) {
				this._startInertia(vx, vy, this._zoom!.scale > 1);
			} else {
				this._settleSlide();
			}
		};
		this.root.addEventListener('touchend', end, options);
		this.root.addEventListener('touchcancel', end, options);
	}

	_keydownHandler(e: KeyboardEvent) {
		console.log('lightbox:', e);
		if(e.key == 'Escape') {
			this.hide();
			e.preventDefault();
			e.stopPropagation();
		}
	}

	_placeLivePhotos() {
		const maxWidth = window.innerWidth, maxHeight = window.innerHeight;
		const livePhotos = this.root.querySelectorAll<LivePhotoElement>('div.live-photo');
		livePhotos.forEach(p => {
			const width = parseInt(p.style.width);
			const height = parseInt(p.style.height);
			const scaledWidth = maxHeight / height * width;
			const scaledHeight = maxWidth / width * height;
			let w = 0, h = 0;
			if(scaledWidth > maxWidth) {
				w = maxWidth;
				h = scaledHeight;
			} else if(scaledHeight > maxHeight) {
				w = scaledWidth;
				h = maxHeight;
			}
			if(w && h) {
				p.style.setProperty('width', `${w}px`, 'important');
				p.style.setProperty('height', `${h}px`, 'important');
			}
		});
	}

	_initMetadata(metadata: string | undefined, to: HTMLElement) {
		let md: unknown;
		try {
			md = JSON.parse(metadata ?? 'null');
			if (!Array.isArray(md) || md.length <= 0 || (md.length & 1) > 0) {
				return;
			}
		} catch {
			return;
		}
		let title = '';
		for(let i=0; i<md.length; i+=2) {
			title += `${md[i+0]}：${md[i+1]}\n`;
		}
		to.title = title;
	}
}

TaoBlog.contentInitializers.push(root => {
	// 取页面上所有的主体可预览对象列表。
	// 指：单张的图片、实况照片、<picture> 元素等。
	const images = root.querySelectorAll<HTMLImageElement>('.entry img:not(.static)');
	const objects = Array.from(images).map(img => {
		const picture = img.closest('picture');
		if(picture) return picture;
		const livePhoto = img.closest<HTMLDivElement>('div.live-photo');
		if(livePhoto) return livePhoto;
		return img;
	});
	window.TaoBlog.lightBox?.destroy();
	const lightBox = new LightBox(objects);
	window.TaoBlog.lightBox = lightBox;
	return () => lightBox.destroy();
});
