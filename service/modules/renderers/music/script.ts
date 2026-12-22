type MusicNoteEvent = { start: number; time: number; pitch: number; duration: number };
type PianoZone = {
	low: number; high: number; root: number; file: string; buffer?: AudioBuffer;
	loop: boolean; loopStart: number; loopEnd: number; tune: number; scale: number;
	gain: number; decay: number; sustain: number; release: number;
};

(() => {
	let context: any, active: any = null, pendingClick: any = null;
	const cancelPendingClick = () => {
		if (pendingClick) clearTimeout(pendingClick.timer);
		pendingClick = null;
	};
	const unlockAudio = () => {
		const AudioContext = window.AudioContext || window.webkitAudioContext;
		if (!AudioContext) throw new Error('浏览器不支持 Web Audio');
		context ||= new AudioContext();
		return context.resume();
	};
	const players = new Set<{ score: HTMLElement; stop(): void }>();
	const createKeyboard = (score: any, onPress: any) => {
		const namespace = 'http://www.w3.org/2000/svg';
		const keyboard = document.createElement('div');
		keyboard.className = 'music-keyboard';
		const svg = document.createElementNS(namespace, 'svg');
		svg.setAttribute('viewBox', '0 0 624 52');
		svg.setAttribute('preserveAspectRatio', 'none');
		const keys = new Map<number, SVGRectElement>(), blackKeys: any[] = [];
		const names = ['C', 'C♯', 'D', 'D♯', 'E', 'F', 'F♯', 'G', 'G♯', 'A', 'A♯', 'B'];
		let white = 0;
		for (let pitch = 21; pitch <= 108; pitch++) {
			const black = [1, 3, 6, 8, 10].includes(pitch % 12);
			const key = document.createElementNS(namespace, 'rect');
			const attributes = { class: `music-key music-key-${black ? 'black' : 'white'}`, 'data-pitch': pitch, x: black ? white * 12 - 3.8 : white * 12 + .3, y: .3, width: black ? 7.6 : 11.4, height: black ? 32 : 51.4, rx: 1 };
			for (const [name, value] of Object.entries(attributes)) key.setAttribute(name, String(value));
			const title = document.createElementNS(namespace, 'title');
			title.textContent = `${names[pitch % 12]}${Math.floor(pitch / 12) - 1}`;
			key.appendChild(title);
			keys.set(pitch, key);
			if (black) blackKeys.push(key);
			else { svg.appendChild(key); white++; }
		}
		blackKeys.forEach((key: SVGRectElement) => svg.appendChild(key));
		keyboard.appendChild(svg);
		keyboard.addEventListener('pointerdown', (event: PointerEvent) => {
			if (event.button !== 0) return;
			const key = (event.target as HTMLElement).closest<HTMLElement>('.music-key')!;
			if (key) onPress(Number(key.dataset.pitch));
		});
		score.appendChild(keyboard);
		let pressed = new Set<number>();
		return (pitches: any) => {
			const next = new Set(Array.from(pitches, (pitch: any) => Math.round(pitch)));
			for (const pitch of pressed) if (!next.has(pitch)) keys.get(pitch)?.classList.remove('is-playing');
			for (const pitch of next) if (!pressed.has(pitch)) keys.get(pitch)?.classList.add('is-playing');
			pressed = next;
		};
	};
	const pianoCache = new Map<string, Promise<PianoZone[]>>(), sampleCache = new Map<string, Promise<AudioBuffer>>();
	const loadPiano = (url: any) => {
		if (!pianoCache.has(url)) {
			const pending = (async () => {
				const response = await fetch(url);
				if (!response.ok) throw new Error('钢琴音源加载失败，请重试');
				const metadata = await response.json();
				return metadata.zones.map((zone: any) => ({ ...zone, loop: false, loopStart: 0, loopEnd: 0, tune: 0, scale: 1, gain: .5, decay: 1, sustain: 0, release: .25 }));
			})();
			pianoCache.set(url, pending);
			pending.catch(() => { if (pianoCache.get(url) === pending) pianoCache.delete(url); });
		}
		return pianoCache.get(url)!;
	};
	const findZone = (piano: PianoZone[], pitch: number) => piano.find((zone: any) => pitch >= zone.low && pitch < zone.high + 1);
	const loadSamples = async (url: string, piano: PianoZone[], events: MusicNoteEvent[], isCurrent: () => boolean) => {
		const needed = Array.from(new Set(events.map((event: any) => findZone(piano, event.pitch)).filter((zone): zone is PianoZone => Boolean(zone))));
		// Single-note auditions load one sample. Scores share decoded samples;
		// failed loads can be retried, with at most four concurrent downloads per playback.
		let index = 0;
		await Promise.all(Array.from({ length: Math.min(4, needed.length) }, async () => {
			while (index < needed.length && isCurrent()) {
				const zone = needed[index++];
				if (zone.buffer) continue;
				const sampleURL = new URL(zone.file, new URL(url, location.href)).href;
				if (!sampleCache.has(sampleURL)) {
					const pending = (async () => {
						const response = await fetch(sampleURL);
						if (!response.ok) throw new Error('钢琴采样加载失败，请重试');
						return context.decodeAudioData(await response.arrayBuffer());
					})();
					sampleCache.set(sampleURL, pending);
					pending.catch(() => { if (sampleCache.get(sampleURL) === pending) sampleCache.delete(sampleURL); });
				}
				zone.buffer = await sampleCache.get(sampleURL);
			}
		}));
	};
	const initialize = () => {
		for (const player of players) {
			if (!player.score.isConnected) {
				player.stop();
				players.delete(player);
			}
		}
		document.querySelectorAll<HTMLElement>('.music-score:not([data-music-ready])').forEach((score: HTMLElement) => {
			score.dataset.musicReady = 'true';
			const playButton = score.querySelector<HTMLButtonElement>('.music-play')!;
			const setPlaying = (playing: any) => {
				playButton.dataset.playing = String(playing);
				playButton.title = playing ? '暂停' : '播放';
			};
			let events, seeks, previews;
			try {
				const encoded = score.dataset.events;
				// Keep cached articles using the earlier plain-JSON format working.
				const data = JSON.parse(((encoded)!.startsWith('{') ? encoded : atob((encoded)!))!);
				if (data.e) {
					const expand = (event: any) => ({ start: event.s, time: event.t, pitch: event.p, duration: event.d });
					events = data.e.map(expand);
					seeks = data.s;
					previews = Object.fromEntries(Object.entries(data.p).map(([start, notes]: [string, any]) => [start, notes.map(expand)]));
				} else ({ events, seeks, previews } = data);
			}
			catch { playButton.title = '无法读取播放数据'; return; }
			const currentTime = score.querySelector<HTMLElement>('.music-current')!;
			const duration = score.querySelector<HTMLElement>('.music-duration')!;
			const total = Math.max(0, ...events.map((event: any) => event.time + event.duration));
			const formatTime = (seconds: any) => `${Math.floor(seconds / 60)}:${String(Math.floor(seconds % 60)).padStart(2, '0')}`;
			let cursor = 0, previewing = false;
			duration.textContent = formatTime(total);
			const setProgress = (time: any) => {
				cursor = Math.max(0, Math.min(total, time));
				playButton.style.setProperty('--music-progress', `${total ? cursor / total * 100 : 0}%`);
				const label = formatTime(cursor);
				if (currentTime.textContent !== label) currentTime.textContent = label;
			};
			setProgress(0);
			const pressKeys = createKeyboard(score, (pitch: any) => play(undefined, true, undefined, pitch));
			// Repair cached markup whose nested viewBox was treated as pixel dimensions.
			// Firefox needs the SVG viewport attributes, not just CSS percentages.
			score.querySelectorAll<SVGSVGElement>('svg > svg.definition-scale').forEach((svg: SVGSVGElement) => {
				svg.setAttribute('width', '100%');
				svg.setAttribute('height', '100%');
			});
			// Verovio supplies note groups; bind hit areas after the SVG is laid out.
			// Renderers can also supply hit rectangles directly.
			const updateHitAreas: any[] = [];
			score.querySelectorAll<SVGGElement>('.music-note[data-start]').forEach((note: SVGGElement) => {
				const head = note.querySelector<SVGGraphicsElement>('.notehead')! || note;
				const hit = document.createElementNS('http://www.w3.org/2000/svg', 'rect');
				for (const [key, value] of Object.entries({ class: 'music-hit', 'data-start': note.dataset.start, 'data-end': note.dataset.start, tabindex: '0', role: 'button', style: 'stroke:none' })) hit.setAttribute(key, (value)!);
				const update = () => {
					const noteMatrix = (note as SVGGraphicsElement).getCTM(), headMatrix = (head as SVGGraphicsElement).getCTM();
					if (!noteMatrix || !headMatrix) return;
					const box = (head as SVGGraphicsElement).getBBox();
					const matrix = noteMatrix.inverse().multiply(headMatrix);
					const corners = [new DOMPoint(box.x, box.y), new DOMPoint(box.x + box.width, box.y + box.height)].map((point: DOMPoint) => point.matrixTransform(matrix));
					for (const [key, value] of Object.entries({ x: corners[0].x - 60, y: corners[0].y - 60, width: corners[1].x - corners[0].x + 120, height: corners[1].y - corners[0].y + 120 })) hit.setAttribute(key, String(value));
				};
				update();
				updateHitAreas.push(update);
				note.appendChild(hit);
			});
			// SVG text metrics can change after the asynchronously loaded music font arrives.
			document.fonts?.ready.then(() => {
				if (score.isConnected) updateHitAreas.forEach((update: any) => update());
			});
			const hits = Array.from(score.querySelectorAll<HTMLElement>('.music-hit'));
			// Stems, accidentals and glyph <use> elements belong to the same note.
			const hitFor = (target: any) => target.closest('.music-hit')! || target.closest('.music-note[data-start]')!?.querySelector('.music-hit')!;
			const nodes = new Set<{ source: AudioBufferSourceNode; gain: GainNode }>();
			let frame = 0, generation = 0, origin = 0, index = 0, ending = 0;
			let highlighted = '';
			const highlight = (positions: any) => {
				const key = Array.from(positions).join(',');
				if (key === highlighted) return;
				highlighted = key;
				hits.forEach((hit: HTMLElement) => hit.classList.toggle('is-playing', positions.has(Number(hit.dataset.start))));
			};
			const player = { score, stop: () => {
				generation++;
				previewing = false;
				if (pendingClick?.player === player) cancelPendingClick();
				clearTimeout(frame);
				for (const node of nodes) { node.source.stop(); node.source.disconnect(); node.gain.disconnect(); }
				nodes.clear();
				highlight(new Set());
				pressKeys([]);
				playButton.disabled = false;
				setPlaying(false);
				if (active === player) active = null;
			} };
			players.add(player);
			const play = async (position: any, preview: boolean = false, seekTime?: any, previewPitch?: any) => {
				cancelPendingClick();
				if (!events.length && previewPitch === undefined) { playButton.title = '乐谱没有可播放的音符'; return; }
				if (active) active.stop();
				player.stop();
				active = player;
				const token = generation;
				previewing = preview;
				setPlaying(!preview);
				playButton.disabled = false;

				try {
					await unlockAudio();
					if (token !== generation) return;
					const piano = await loadPiano(score.dataset.piano);
					if (token !== generation) return;
					// The first occurrence of a source position is used for repeated passages.
					const from = preview ? 0 : seekTime ?? (position === undefined ? 0 : seeks[position]);
					if (!Number.isFinite(from)) { player.stop(); return; }
					const sequence = previewPitch !== undefined ? [{ start: -1, time: 0, pitch: previewPitch, duration: .5 }] : preview ? previews?.[position] || events.filter((event: any) => event.start === position && event.time === seeks[position]).map((event: any) => ({ ...event, time: 0 })) : events.filter((event: any) => event.time + event.duration > from + 1e-6).map((event: any) => ({ ...event, time: Math.max(from, event.time), duration: event.duration - Math.max(0, from - event.time) }));
					await loadSamples(score.dataset.piano!, piano, sequence, () => token === generation);
					if (token !== generation) return;
					index = 0;
					origin = context.currentTime + .05 - from;
					if (!sequence.length) { player.stop(); return; }
					ending = Math.max(...sequence.map((event: any) => event.time + event.duration));
					playButton.disabled = false;

					const tick = () => {
						if (token !== generation) return;
						const now = context.currentTime - origin;
						if (!preview) setProgress(Math.max(from, now));
						while (index < sequence.length && sequence[index].time <= now + 1.2) {
							const event = sequence[index++];
							if (event.time + event.duration <= now) continue;
							const zone = findZone(piano, event.pitch);
							if (!zone) continue;
							const source = context.createBufferSource(), gain = context.createGain();
							const start = Math.max(context.currentTime, origin + event.time);
							const duration = Math.max(.02, origin + event.time + event.duration - start);
							source.buffer = zone.buffer;
							source.loop = zone.loop;
							source.loopStart = zone.loopStart;
							source.loopEnd = zone.loopEnd;
							source.playbackRate.value = 2 ** (((event.pitch - zone.root + zone.tune) * zone.scale) / 12);
							const volume = .6 * zone.gain;
							const heldVolume = Math.max(.0001, volume * 10 ** (-zone.sustain * Math.min(duration / zone.decay, 1) / 20));
							gain.gain.setValueAtTime(volume, start);
							gain.gain.exponentialRampToValueAtTime(heldVolume, start + duration);
							gain.gain.exponentialRampToValueAtTime(.0001, start + duration + zone.release);
							source.connect(gain).connect(context.destination);
							const node = { source, gain };
							nodes.add(node);
							source.onended = () => { source.disconnect(); gain.disconnect(); nodes.delete(node); };
							source.start(start);
							source.stop(start + duration + zone.release);
						}
						// Use the audio clock, not the scheduling lookahead. A set keeps
						// overlapping instances of the same pitch held until the last ends.
						const sounding = sequence.filter((event: any) => event.time <= now && event.time + event.duration > now);
						highlight(new Set(sounding.map((event: any) => event.start)));
						pressKeys(sounding.map((event: any) => event.pitch));
						if (now >= ending + Math.max(...piano.map((zone: any) => zone.release)) + .05) { player.stop(); return; }
						frame = setTimeout(tick, 50);
					};
					tick();
				} catch (error: any) { if (token === generation) { player.stop(); playButton.title = '播放失败：' + error.message; } }
			};
			playButton.addEventListener('click', () => {
				if (active === player && !previewing && pendingClick?.player !== player) { player.stop(); return; }
				const selected = score.querySelector<HTMLElement>('.music-hit.is-selected')!;
				if (selected) play(Number(selected.dataset.start));
				else play(undefined, false, cursor >= total ? 0 : cursor);
			});
			const select = (hit: any) => {
				const start = Number(hit.dataset.start), end = Number(hit.dataset.end);
				hits.forEach((item: HTMLElement) => item.classList.toggle('is-selected', item === hit));
				score.dispatchEvent(new CustomEvent('music-select', { bubbles: true, detail: { start, end } }));
				return start;
			};
			score.addEventListener('click', (event: Event) => {
				const hit = hitFor((event.target as HTMLElement));
				if (!hit) return;
				cancelPendingClick();
				const start = select(hit);
				if ((event as MouseEvent).detail > 1) return;
				if (active) active.stop();
				// Unlock audio in the user gesture, before waiting to distinguish
				// a single click from the first click of a double click.
				try { unlockAudio().catch((error: any) => { playButton.title = '播放失败：' + error.message; }); }
				catch (error: any) { playButton.title = '播放失败：' + error.message; return; }
				active = player;
				pendingClick = { player, timer: setTimeout(() => {
					pendingClick = null;
					play(start, true);
				}, 250) };
			});
			score.addEventListener('dblclick', (event: Event) => {
				const hit = hitFor((event.target as HTMLElement));
				if (!hit) return;
				event.preventDefault();
				cancelPendingClick();
				play(select(hit));
			});
			score.addEventListener('keydown', (event: Event) => {
				if ((event.target as HTMLElement).matches('.music-hit') && ['Enter', ' '].includes((event as KeyboardEvent).key)) { event.preventDefault(); play(select((event.target as HTMLElement)), !(event as KeyboardEvent).shiftKey); }
			});
			score.querySelector<HTMLElement>('.music-controls')!.hidden = false;
			playButton.disabled = !events.length;
		});
	};
	if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', initialize, { once: true });
	else initialize();
	new MutationObserver(initialize).observe(document.documentElement, { childList: true, subtree: true });
	window.addEventListener('pagehide', () => { cancelPendingClick(); active?.stop(); });
})();
