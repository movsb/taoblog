class API {
	static async listFiles() {
		const rsp = await fetch('/api/files');
		const json = await rsp.json();
		return json;
	}
	static async deleteFile(path: any) {
		return fetch(path, { method: 'DELETE'});
	}
}

class UI {
	declare _preview: HTMLDivElement;
	declare _img: HTMLImageElement;
	declare _video: HTMLVideoElement;
	declare _lastActive: HTMLLIElement | null;

	constructor() {
		/** @type {HTMLDivElement} */
		this._preview = (document.querySelector<HTMLElement>('.preview')! as HTMLDivElement);
		/** @type {HTMLImageElement} */
		this._img = this._preview.querySelector<HTMLImageElement>('img')!;
		/** @type {HTMLVideoElement} */
		this._video = this._preview.querySelector<HTMLVideoElement>('video')!;

		/** @type {HTMLLIElement} */
		this._lastActive = null;

		this._preview.querySelector<HTMLElement>('.toggle')!.addEventListener('click', (e: Event) => {
			e.preventDefault();
			this._preview.classList.toggle('full');
		});
	}

	async preview(imageURL?: any, videoURL?: any) {
		this._img.style.display = 'none';
		this._video.style.display = 'none';
		if(imageURL) {
			this._img.style.display = 'block';
			this._img.src = imageURL;
		}
		if(videoURL) {
			this._video.style.display = 'block';
			this._video.src = videoURL;
			await this._video.play();
		}
	}

	setBasic(li: any, file: any) {
		li._isImage = true;

		/** @type {HTMLFormElement} */
		const form = li.querySelector('form')! as HTMLFormElement;

		/** @type {HTMLSpanElement} */
		const name = form.querySelector<HTMLElement>('.name')! as HTMLSpanElement;
		name.textContent = file.Name;

		/** @type {HTMLSpanElement} */
		const size = form.querySelector<HTMLElement>('.size1')! as HTMLSpanElement;
		size.textContent = file.Size;
	}

	handleSelect = (e: any) => {
		const li = (e.target as HTMLElement).closest<HTMLLIElement>('li');
		if (!li) return;
		if (li != this._lastActive) {
			this._lastActive && this._lastActive.classList.remove('selected');
			li.classList.add('selected');
			this._lastActive = li;
			this.preview();
		}
	}

	handleViewRaw = (li: any) => {
		const { textContent: name } = li.querySelector('.name')!;
		const path = `/in/${name}`;
		if(li._isImage) {
			this.preview(path, undefined);
		}
		if(li._isVideo) {
			this.preview(undefined, path);
		}
	}
	handleDelete = async (li: any) => {
		const path = li._path; // 含查询。
		if(path) {
			await API.deleteFile(path);
			li._valid = false;
		}
	}

	initImage(li: any, file: any) {
		li._isImage = true;

		/** @type {HTMLFormElement} */
		const form = li.querySelector('form')! as HTMLFormElement;

		form.addEventListener('submit', async (e: SubmitEvent) => {
			e.preventDefault();

			if(!li._valid) {
				/** @type {HTMLInputElement} */
				const { value } = (form.elements as NamedFormElements)['q'];
				const rsp = await fetch('/api/image', {
					method: 'POST',
					body: JSON.stringify({
						Name: file.Name,
						Q: +value,
					}),
				});
				const json = await rsp.json();
				const size2 = form.querySelector<HTMLElement>('.size2')!;
				size2.textContent = json.Size;
				const path = `/out/${json.Path}?t=${new Date().getTime()}`;
				this.preview(path, undefined);
				li._path = path;
				li._valid = true;
			} else {
				this.preview(li._path);
			}
		});

		form.querySelector<HTMLElement>('div.video')!.style.display = 'none';
	}

	initVideo(li: any, file: any) {
		li._isVideo = true;

		/** @type {HTMLFormElement} */
		const form = li.querySelector('form')! as HTMLFormElement;

		form.addEventListener('submit', async (e: SubmitEvent) => {
			e.preventDefault();

			if(!li._valid) {
				const { value } = (form.elements as NamedFormElements)['crf'];
				const rsp = await fetch('/api/video', {
					method: 'POST',
					body: JSON.stringify({
						Name: file.Name,
						CRF: - +value,
					}),
				});
				const json = await rsp.json();
				const size2 = form.querySelector<HTMLElement>('.size2')!;
				size2.textContent = json.Size;
				const path = `/out/${json.Path}?t=${new Date().getTime()}`;
				this.preview(undefined, path);
				li._path = path;
				li._valid = true;
			} else {
				this.preview(undefined, li._path);
			}
		});

		form.querySelector<HTMLElement>('div.image')!.style.display = 'none';
	}

	async listFiles() {
		const files = await API.listFiles();
		/** @type {HTMLTemplateElement} */
		const tmpl = document.querySelector<HTMLElement>('#file')! as HTMLTemplateElement;
		const ol = document.querySelector<HTMLElement>('#list')!;

		files.forEach((file: any) => {
			const clone = tmpl.content.cloneNode(true);

			/** @type {HTMLLIElement} */
			const li = (clone as DocumentFragment).firstElementChild as HTMLLIElement;

			this.setBasic(li, file);

			li.addEventListener('click', this.handleSelect);

			li.querySelectorAll<HTMLElement>('.raw').forEach((button: HTMLElement) => {
				button.addEventListener('click', (e: Event) => {
					e.preventDefault();
					e.stopPropagation();
					this.handleViewRaw(li);
				});
			});
			li.querySelectorAll<HTMLInputElement>('input[type="range"]').forEach((range: HTMLElement) => {
				range.addEventListener('change', (e: Event) => {
					li._valid = false;
				});
			});
			li.querySelector<HTMLElement>('.delete')!.addEventListener('click', () => {
				this.handleDelete(li);
			});

			/** @type {string} */
			const type = file.Type as string;
			if(type.startsWith('image/')) {
				this.initImage(li, file);
			} else if (type.startsWith('video/')) {
				this.initVideo(li, file);
			}

			ol.appendChild(li);
		});
	}
}

document.addEventListener('DOMContentLoaded', async () => {
	const ui = new UI();
	await ui.listFiles();
}, {once: true});
