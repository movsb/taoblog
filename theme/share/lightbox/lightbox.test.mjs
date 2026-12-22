import assert from 'node:assert/strict';
import test from 'node:test';
import { readFileSync } from 'node:fs';
import vm from 'node:vm';

function setup({ reducedMotion = false } = {}) {
	let now = 0, frameId = 0;
	const frames = new Map();
	const visibilityAnimations = [];
	const advance = (ms = 16) => {
		now += ms;
		for(const animation of visibilityAnimations) {
			if(!animation.canceled && !animation.finished && now >= animation.endsAt) {
				animation.finished = true;
				animation.onfinish?.();
			}
		}
		const pending = [...frames.values()];
		frames.clear();
		pending.forEach(frame => frame(now));
	};
	const finish = () => {
		for(let i = 0; frames.size && i < 120; i++) advance();
		assert.equal(frames.size, 0, 'inertia must stop scheduling frames');
	};
	const root = new EventTarget();
	const classes = new Set();
	const animations = [];
	const image = {
		style: {},
		animate(keyframes, options) {
			const animation = { keyframes, options, canceled: false, cancel() { this.canceled = true; } };
			animations.push(animation);
			return animation;
		},
	};
	Object.assign(root, {
		style: {},
		animate(keyframes, options) {
			const animation = { keyframes, options, endsAt: now + options.duration, canceled: false, cancel() { this.canceled = true; } };
			visibilityAnimations.push(animation);
			return animation;
		},
		remove() {},
		classList: { add: name => classes.add(name), remove: name => classes.delete(name) },
		clientWidth: 300,
		clientHeight: 600,
		scrollLeft: 0,
		children: Array.from({ length: 3 }, () => ({ querySelector: selector => selector === 'img' ? image : null, contains: target => target === image })),
		querySelectorAll: () => [],
		getBoundingClientRect: () => ({ left: 0, top: 0, width: 300, height: 600 }),
		scrollTo({ left }) { this.scrollLeft = left; },
	});
	const document = new EventTarget();
	const pageClasses = new Set();
	document.documentElement = {
		classList: { add: name => pageClasses.add(name), remove: name => pageClasses.delete(name) },
	};
	document.createElement = () => ({ firstElementChild: root });
	document.body = { appendChild() {} };
	const context = {
		document, window: new EventTarget(), TaoBlog: { contentInitializers: [] },
		AbortController, console, setTimeout, clearTimeout,
		getComputedStyle: () => ({ width: '300px', opacity: root.computedOpacity ?? root.style.opacity ?? '1' }),
		HTMLImageElement: class {}, HTMLPictureElement: class {},
		performance: { now: () => now },
		requestAnimationFrame: frame => { frames.set(++frameId, frame); return frameId; },
		cancelAnimationFrame: id => frames.delete(id),
	};
	context.window.matchMedia = () => ({ matches: reducedMotion });
	context.window.TaoBlog = context.TaoBlog;
	const source = readFileSync(new URL('./lightbox.js', import.meta.url), 'utf8');
	vm.runInNewContext(source, context);
	context.TaoBlog.contentInitializers[0]({ querySelectorAll: () => [] });
	const box = context.TaoBlog.lightBox;
	const dispatch = (type, properties = {}) => {
		const event = new Event(type, { cancelable: true });
		Object.assign(event, { clientX: 150, clientY: 300, deltaX: 0, deltaY: 0, deltaMode: 0 }, properties);
		root.dispatchEvent(event);
		return event;
	};
	const touch = (type, points) => dispatch(type, { touches: points.map(([clientX, clientY]) => ({ clientX, clientY })) });
	return { box, root, image, classes, pageClasses, touch, dispatch, advance, finish, frames, animations, visibilityAnimations };
}

test('click restoration animates zoom and pan back to fit without delaying logical reset', () => {
	const { box, image, dispatch, animations } = setup();
	dispatch('wheel', { ctrlKey: true, deltaY: -100 * Math.log(2), clientX: 100 });
	assert.equal(animations.length, 0, 'pinching stays immediate');
	const transform = image.style.transform;
	dispatch('click');
	assert.equal(box._zoom, null);
	assert.equal(image.style.transform, '');
	assert.equal(animations.length, 1);
	assert.equal(animations[0].keyframes[0].transform, transform);
	assert.equal(animations[0].keyframes[1].transform, 'none');
	assert.equal(animations[0].options.duration, 240);
	animations[0].onfinish();
	assert.equal(box._zoomResetAnimation, null);
});

test('closing or starting another gesture cancels the restore animation', () => {
	for(const interruption of ['click', 'touch', 'wheel']) {
		const { box, root, touch, dispatch, animations, advance } = setup();
		root.style.display = 'flex';
		dispatch('wheel', { ctrlKey: true, deltaY: -100 * Math.log(2) });
		dispatch('click');
		if(interruption === 'click') { dispatch('click'); advance(200); }
		if(interruption === 'touch') touch('touchstart', [[150, 300]]);
		if(interruption === 'wheel') dispatch('wheel', { ctrlKey: true, deltaY: -10 });
		assert.equal(animations[0].canceled, true);
		assert.equal(box._zoomResetAnimation, null);
	}
});

test('reduced motion restores immediately without animation', () => {
	const { box, image, dispatch, animations } = setup({ reducedMotion: true });
	dispatch('wheel', { ctrlKey: true, deltaY: -100 * Math.log(2) });
	dispatch('click');
	assert.equal(animations.length, 0);
	assert.equal(image.style.transform, '');
	assert.equal(box._zoom, null);
});

test('opening fades in and closing retains image state and page lock until fade completes', () => {
	const { box, root, image, pageClasses, dispatch, advance, visibilityAnimations } = setup();
	box.view(0, { querySelector: () => null });
	assert.equal(visibilityAnimations[0].keyframes[0].opacity, 0);
	assert.equal(visibilityAnimations[0].keyframes[1].opacity, 1);
	advance(200);
	assert.equal(box._visibilityAnimation, null);
	dispatch('wheel', { ctrlKey: true, deltaY: -100 * Math.log(2) });
	const transform = image.style.transform;
	box.hide();
	assert.equal(image.style.transform, transform);
	assert.equal(pageClasses.has('lightbox-open'), true);
	assert.equal(root.style.display, 'flex');
	const closing = visibilityAnimations.at(-1);
	assert.equal(closing.keyframes[0].opacity, 1);
	assert.equal(closing.keyframes[1].opacity, 0);
	box.hide();
	assert.equal(visibilityAnimations.at(-1), closing, 'repeated close does not restart the fade');
	advance(200);
	assert.equal(root.style.display, 'none');
	assert.equal(image.style.transform, '');
	assert.equal(pageClasses.has('lightbox-open'), false);
});

test('reopening during a fade cancels stale close completion and resumes from current opacity', () => {
	const { box, root, pageClasses, advance, visibilityAnimations } = setup();
	const item = { querySelector: () => null };
	box.view(0, item);
	advance(200);
	box.hide();
	const closing = visibilityAnimations.at(-1);
	root.computedOpacity = .4;
	box.view(1, item);
	assert.equal(closing.canceled, true);
	assert.equal(visibilityAnimations.at(-1).keyframes[0].opacity, .4);
	closing.onfinish();
	advance(200);
	assert.equal(root.style.display, 'flex');
	assert.equal(pageClasses.has('lightbox-open'), true);
	assert.equal(box._closing, false);
});

test('destroy cancels a pending fade and unlocks the page immediately', () => {
	const { box, root, pageClasses, advance, visibilityAnimations } = setup();
	box.view(0, { querySelector: () => null });
	box.hide();
	const closing = visibilityAnimations.at(-1);
	box.destroy();
	assert.equal(closing.canceled, true);
	assert.equal(root.style.display, 'none');
	assert.equal(pageClasses.has('lightbox-open'), false);
	advance(300);
	assert.equal(root.style.display, 'none');
});

test('reduced motion opens and closes without fading or delaying page unlock', () => {
	const { box, root, pageClasses, visibilityAnimations } = setup({ reducedMotion: true });
	box.view(0, { querySelector: () => null });
	assert.equal(root.style.display, 'flex');
	box.hide();
	assert.equal(root.style.display, 'none');
	assert.equal(pageClasses.has('lightbox-open'), false);
	assert.equal(visibilityAnimations.length, 0);
});

test('opening locks page scrolling and closing restores it across repeated views', () => {
	const { box, pageClasses, advance } = setup();
	const item = { querySelector: () => null };
	assert.equal(pageClasses.has('lightbox-open'), false);
	box.view(0, item);
	box.view(1, item);
	assert.equal(pageClasses.has('lightbox-open'), true);
	box.hide();
	advance(200);
	assert.equal(pageClasses.has('lightbox-open'), false);
	box.hide();
	assert.equal(pageClasses.has('lightbox-open'), false);
});

test('desktop first click resets zoom and pan and the next click fades out', () => {
	const { box, image, root, pageClasses, dispatch, advance } = setup();
	box.view(0, { querySelector: () => null });
	dispatch('wheel', { ctrlKey: true, deltaY: -100 * Math.log(2), clientX: 100 });
	dispatch('click', { detail: 1 });
	assert.equal(box._zoom, null);
	assert.equal(image.style.transform, '');
	assert.equal(root.style.display, 'flex');
	assert.equal(pageClasses.has('lightbox-open'), true);
	dispatch('click', { detail: 2 });
	assert.equal(root.style.display, 'flex');
	advance(200);
	assert.equal(root.style.display, 'none');
	assert.equal(pageClasses.has('lightbox-open'), false);
});

test('phone first tap restores the image and the next tap closes', () => {
	const { box, image, root, touch, dispatch, advance } = setup();
	root.style.display = 'flex';
	dispatch('wheel', { ctrlKey: true, deltaY: -100 * Math.log(2) });
	for(let i = 0; i < 2; i++) {
		touch('touchstart', [[150, 300]]);
		touch('touchend', []);
		dispatch('click', { detail: 1 });
		advance(200);
		assert.equal(root.style.display, i === 0 ? 'flex' : 'none');
	}
	assert.equal(box._zoom, null);
	assert.equal(image.style.transform, '');
});

test('clicking an image already at its original scale starts closing without a click delay', () => {
	const { box, root, dispatch, advance } = setup();
	box.view(0, { querySelector: () => null });
	dispatch('click', { detail: 1 });
	assert.equal(box._closing, true);
	advance(200);
	assert.equal(root.style.display, 'none');
});

test('a click synthesized after dragging does not close the lightbox', () => {
	const { root, touch, dispatch, advance, finish } = setup();
	root.style.display = 'flex';
	touch('touchstart', [[250, 300]]);
	advance(40);
	touch('touchmove', [[150, 300]]);
	touch('touchend', []);
	dispatch('click');
	finish();
	assert.equal(root.style.display, 'flex');
});

test('tapping an enlarged image while coasting restores it and cancels inertia', () => {
	const { box, root, touch, dispatch, advance, frames } = setup();
	root.style.display = 'flex';
	dispatch('wheel', { ctrlKey: true, deltaY: -100 * Math.log(2) });
	touch('touchstart', [[150, 300]]);
	advance(40);
	touch('touchmove', [[190, 320]]);
	touch('touchend', []);
	advance();
	assert.ok(frames.size > 0);
	touch('touchstart', [[150, 300]]);
	touch('touchend', []);
	dispatch('click');
	assert.equal(frames.size, 0);
	assert.equal(box._zoom, null);
	assert.equal(root.style.display, 'flex');
});

test('pinch zoom stays local, follows the focal point, and continues as a one-finger pan', () => {
	const { box, image, touch } = setup();
	assert.equal(touch('touchstart', [[50, 300], [150, 300]]).defaultPrevented, true);
	assert.equal(touch('touchmove', [[0, 300], [200, 300]]).defaultPrevented, true);
	assert.equal(box._zoom.scale, 2);
	assert.equal(box._zoom.x, 50);
	assert.match(image.style.transform, /scale\(2\)/);
	touch('touchend', [[200, 300]]);
	touch('touchmove', [[230, 340]]);
	assert.equal(box._zoom.x, 80);
	assert.equal(box._zoom.y, 40);
	touch('touchend', []);
	assert.equal(box._touch, null);
	assert.equal(box._suppressClick, true);
	box.hide();
	assert.equal(image.style.transform, '');
	assert.equal(box._zoom, null);
});

test('pinch scale is bounded and shrinking to fit clears the pan offset', () => {
	const { box, touch } = setup();
	touch('touchstart', [[100, 300], [200, 300]]);
	touch('touchmove', [[-500, 300], [800, 300]]);
	assert.equal(box._zoom.scale, 10);
	touch('touchmove', [[145, 300], [155, 300]]);
	assert.equal(box._zoom.scale, 1);
	assert.equal(box._zoom.x, 0);
	assert.equal(box._zoom.y, 0);
});

test('single-finger swiping still changes slides and restores scroll snapping on cancel', () => {
	const { box, root, classes, touch } = setup();
	touch('touchstart', [[280, 300]]);
	assert.equal(classes.has('touching'), true);
	touch('touchmove', [[50, 300]]);
	assert.equal(root.scrollLeft, 230);
	touch('touchend', []);
	assert.equal(root.scrollLeft, 310);
	assert.equal(classes.has('touching'), false);
	touch('touchstart', [[100, 300]]);
	touch('touchcancel', []);
	assert.equal(box._touch, null);
	assert.equal(classes.has('touching'), false);
});

test('trackpad pinch zooms around the cursor and two-finger scrolling pans the enlarged image', () => {
	const { box, image, dispatch } = setup();
	assert.equal(dispatch('wheel', { deltaY: 20 }).defaultPrevented, false);
	assert.equal(dispatch('wheel', { ctrlKey: true, deltaY: -100 * Math.log(2), clientX: 100 }).defaultPrevented, true);
	assert.equal(box._zoom.scale, 2);
	assert.equal(box._zoom.x, 50);
	assert.match(image.style.transform, /scale\(2\)/);
	assert.equal(dispatch('wheel', { deltaX: 20, deltaY: 30 }).defaultPrevented, true);
	assert.equal(box._zoom.x, 30);
	assert.equal(box._zoom.y, -30);
	dispatch('wheel', { ctrlKey: true, deltaY: 10000 });
	assert.equal(box._zoom.scale, 1);
	assert.equal(box._zoom.x, 0);
	assert.equal(dispatch('wheel', { deltaY: 20 }).defaultPrevented, false);
	box.hide();
	assert.equal(image.style.transform, '');
});

test('Safari gestures zoom cumulatively across gestures without counting wheel events twice', () => {
	const { box, dispatch } = setup();
	assert.equal(dispatch('gesturestart', { scale: 1 }).defaultPrevented, true);
	assert.equal(dispatch('gesturechange', { scale: 2 }).defaultPrevented, true);
	assert.equal(box._zoom.scale, 2);
	assert.equal(dispatch('wheel', { ctrlKey: true, deltaY: -100 }).defaultPrevented, true);
	assert.equal(box._zoom.scale, 2);
	assert.equal(dispatch('gestureend', { scale: 2 }).defaultPrevented, true);
	assert.equal(box._gesture, null);
	dispatch('gesturestart', { scale: 1 });
	dispatch('gesturechange', { scale: 1.5 });
	assert.equal(box._zoom.scale, 3);
	box.hide();
	assert.equal(box._gesture, null);
});

test('Safari gesture events do not apply zoom again during touchscreen pinching', () => {
	const { box, touch, dispatch } = setup();
	touch('touchstart', [[100, 300], [200, 300]]);
	dispatch('gesturestart', { scale: 1 });
	touch('touchmove', [[50, 300], [250, 300]]);
	dispatch('gesturechange', { scale: 2 });
	assert.equal(box._zoom.scale, 2);
	assert.equal(box._gesture, null);
});

test('wheel zoom normalizes line and page deltas and respects scale limits', () => {
	const { box, dispatch } = setup();
	dispatch('wheel', { ctrlKey: true, deltaMode: 1, deltaY: -1 });
	assert.equal(box._zoom.scale, Math.exp(16 / 100));
	dispatch('wheel', { ctrlKey: true, deltaMode: 2, deltaY: -1 });
	assert.equal(box._zoom.scale, 10);
	dispatch('wheel', { ctrlKey: true, deltaMode: 2, deltaY: 1 });
	assert.equal(box._zoom.scale, 1);
});

test('a quick phone swipe coasts gradually and settles on a slide', () => {
	const { box, root, classes, touch, advance, finish } = setup();
	touch('touchstart', [[250, 300]]);
	advance(50);
	touch('touchmove', [[150, 300]]);
	touch('touchend', []);
	assert.equal(root.scrollLeft, 100);
	assert.notEqual(box._inertia, null);
	assert.equal(classes.has('touching'), true);
	advance();
	const firstStep = root.scrollLeft - 100;
	const position = root.scrollLeft;
	advance();
	const nextStep = root.scrollLeft - position;
	assert.ok(firstStep > nextStep && nextStep > 0, 'movement decelerates');
	finish();
	assert.equal(root.scrollLeft, 620);
	assert.equal(box._inertia, null);
	assert.equal(classes.has('touching'), false);
});

test('slide settling does not stall then jump when scroll positions are rounded', () => {
	for(const quantum of [1, .5]) {
		for(const reverse of [false, true]) {
			const { box, root, touch, advance } = setup();
			let position = reverse ? 310 : 0;
			Object.defineProperty(root, 'scrollLeft', {
				get: () => position,
				set: value => { position = Math.round(value / quantum) * quantum; },
			});
			touch('touchstart', [[reverse ? 100 : 200, 300]]);
			advance(120);
			touch('touchmove', [[reverse ? 200 : 100, 300]]);
			touch('touchend', []);
			const target = reverse ? 0 : 310;
			let lastPosition = position;
			let stalled = 0;
			for(let time = 0; time < 480; time += 16) {
				advance();
				assert.ok(reverse ? position <= lastPosition : position >= lastPosition, 'settling never reverses direction');
				stalled = position === lastPosition && Math.abs(target - position) > 1 ? stalled + 16 : 0;
				assert.ok(stalled < 80, 'no visible pause before reaching the target');
				if(box._inertia == null) assert.ok(Math.abs(position - lastPosition) <= 1, 'final frame has no forced jump');
				lastPosition = position;
			}
			assert.equal(position, target);
			assert.equal(box._inertia, null, 'settling completes within 480 ms');
		}
	}
});

test('enlarged images coast in both axes and stop at their bounds', () => {
	const { box, touch, dispatch, advance, finish } = setup();
	dispatch('wheel', { ctrlKey: true, deltaY: -100 * Math.log(2) });
	touch('touchstart', [[150, 300]]);
	advance(40);
	touch('touchmove', [[190, 320]]);
	touch('touchend', []);
	assert.equal(box._zoom.x, 40);
	advance();
	assert.ok(box._zoom.x > 40);
	assert.ok(box._zoom.y > 20);
	finish();
	assert.equal(box._zoom.x, 150);
	assert.ok(box._zoom.y > 100 && box._zoom.y < 150);
});

test('holding still before release, pinch release, and touch cancellation do not fling', () => {
	for(const ending of ['hold', 'pinch', 'cancel']) {
		const { box, touch, advance, frames } = setup();
		touch('touchstart', [[250, 300]]);
		advance(40);
		touch('touchmove', [[150, 300]]);
		if(ending === 'hold') advance(100);
		if(ending === 'pinch') {
			touch('touchstart', [[100, 300], [200, 300]]);
			advance(40);
			touch('touchmove', [[50, 300], [250, 300]]);
		}
		touch(ending === 'cancel' ? 'touchcancel' : 'touchend', []);
		assert.equal(box._inertia, null);
		assert.equal(frames.size, 0);
	}
});

test('new touches, closing, and trackpad input immediately cancel phone inertia', () => {
	for(const interruption of ['touch', 'hide', 'wheel']) {
		const { box, root, touch, dispatch, advance, frames } = setup();
		touch('touchstart', [[250, 300]]);
		advance(40);
		touch('touchmove', [[150, 300]]);
		touch('touchend', []);
		advance();
		const position = root.scrollLeft;
		if(interruption === 'touch') touch('touchstart', [[150, 300]]);
		if(interruption === 'hide') box.hide();
		if(interruption === 'wheel') dispatch('wheel', { deltaX: 10 });
		assert.equal(frames.size, 0);
		advance(200);
		assert.equal(root.scrollLeft, position);
		if(interruption === 'touch') assert.equal(box._suppressClick, true, 'tap to stop must not close the lightbox');
	}
});

test('inertia travels the same distance at 60 Hz and 120 Hz', () => {
	const positions = [1000 / 60, 1000 / 120].map(interval => {
		const { box, touch, dispatch, advance } = setup();
		dispatch('wheel', { ctrlKey: true, deltaY: -100 * Math.log(5) });
		touch('touchstart', [[150, 300]]);
		advance(40);
		touch('touchmove', [[170, 310]]);
		touch('touchend', []);
		for(let t = 0; t < 480 - .1; t += interval) advance(interval);
		return [box._zoom.x, box._zoom.y];
	});
	assert.ok(Math.abs(positions[0][0] - positions[1][0]) < .001);
	assert.ok(Math.abs(positions[0][1] - positions[1][1]) < .001);
});
