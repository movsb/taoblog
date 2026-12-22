/**
 * @import { thumbHashToDataURL } from "./thumbhash/thumbhash";
 */

TaoBlog.contentInitializers.push((root: any) => {
	TaoBlog.contentNodes(root, '.entry video[data-thumb-hash]:not(.static)', 'thumbnails').forEach((video: any) => {
		if (!video.getAttribute('poster')?.trim()) {
			const bytes = Uint8Array.fromBase64(video.dataset.thumbHash);
			const poster = thumbHashToDataURL(bytes);
			video.poster = poster;
			const removePoster = () => {
				if (video.getAttribute('poster') === poster) {
					video.removeAttribute('poster');
				}
			};
			if (video.readyState >= HTMLMediaElement.HAVE_CURRENT_DATA) {
				removePoster();
			} else {
				video.addEventListener('loadeddata', removePoster, {once: true});
			}
		}
		video.removeAttribute('data-thumb-hash');
	});

	/** @type {NodeListOf<HTMLImageElement>} */
	const images = TaoBlog.contentNodes<HTMLImageElement>(root, '.entry img[data-thumb-hash]:not(.static)', 'thumbnails');
	images.forEach(async (img: HTMLImageElement) => {
		const removeHash = () => {
			img.removeAttribute('data-thumb-hash');
		};

		if(img.complete) { return removeHash(); }

		const bytes = Uint8Array.fromBase64((img.dataset.thumbHash)!);
		const dataURL = thumbHashToDataURL(bytes);

		img.style.backgroundImage = `url("${dataURL}")`;
		img.style.backgroundRepeat = 'no-repeat';
		img.style.backgroundSize = 'cover';

		img.addEventListener('load', ()=>{
			img.style.removeProperty('background-image');
			img.style.removeProperty('background-repeat');
			img.style.removeProperty('background-size');

			removeHash();
		});
	});
});
