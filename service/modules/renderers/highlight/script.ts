function syncCodeScroll(img: any) {
	let container = img.parentElement;
	let tr = container.querySelector(':scope .lntable tr')!;
	let td =  container.querySelector(':scope .lntable .lntd:first-child')!;
	let rafId: number | null = null;
	tr.onscroll = () => {
		if (rafId !== null) return;
		rafId = requestAnimationFrame(() => {
			td.style.transform = `translateY(${-tr.scrollTop}px)`;
			rafId = null;
		});
	};
	img.remove();
}
