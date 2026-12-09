(() => {
	let context, active = null, pendingClick = null;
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
	const players = new Set();
	const pianoCache = new Map();
	const loadPiano = url => {
		if (!pianoCache.has(url)) {
			const pending = (async () => {
				const [metadataResponse, audioResponse] = await Promise.all([
					fetch(url), fetch(new URL('piano.wav', new URL(url, location.href)))
				]);
				if (!metadataResponse.ok || !audioResponse.ok) throw new Error('钢琴音源加载失败，请重试');
				const metadata = await metadataResponse.json();
				const audio = await context.decodeAudioData(await audioResponse.arrayBuffer());
				// decodeAudioData may resample to the device rate. Convert SF2 frame
				// offsets before splitting the packed waveform into individual samples.
				const ratio = audio.sampleRate / metadata.sampleRate;
				return metadata.zones.map(zone => {
					const begin = Math.round(zone.start * ratio), end = Math.round(zone.end * ratio);
					const buffer = context.createBuffer(1, end - begin, audio.sampleRate);
					buffer.copyToChannel(audio.getChannelData(0).subarray(begin, end), 0);
					return { ...zone, buffer, loopStart: zone.loopStart / metadata.sampleRate, loopEnd: zone.loopEnd / metadata.sampleRate };
				});
			})();
			pianoCache.set(url, pending);
			pending.catch(() => { if (pianoCache.get(url) === pending) pianoCache.delete(url); });
		}
		return pianoCache.get(url);
	};
	const initialize = () => {
		// Remove source elements from previously cached rendered articles too.
		document.querySelectorAll('.abc-score .abc-source').forEach(source => (source.closest('details') || source).remove());
		for (const player of players) {
			if (!player.score.isConnected) {
				player.stop();
				players.delete(player);
			}
		}
		document.querySelectorAll('.abc-score:not([data-abc-ready])').forEach(score => {
			score.dataset.abcReady = 'true';
			const playButton = score.querySelector('.abc-play');
			const setPlaying = playing => {
				playButton.dataset.playing = String(playing);
				playButton.title = playing ? '暂停' : '播放';
			};
			let events, seeks, previews;
			try {
				const encoded = score.dataset.events;
				// Keep cached articles using the earlier plain-JSON format working.
				const data = JSON.parse(encoded.startsWith('{') ? encoded : atob(encoded));
				if (data.e) {
					const expand = event => ({ start: event.s, time: event.t, pitch: event.p, duration: event.d });
					events = data.e.map(expand);
					seeks = data.s;
					previews = Object.fromEntries(Object.entries(data.p).map(([start, notes]) => [start, notes.map(expand)]));
				} else ({ events, seeks, previews } = data);
			}
			catch { playButton.title = '无法读取播放数据'; return; }
			const currentTime = score.querySelector('.abc-current');
			const duration = score.querySelector('.abc-duration');
			const total = Math.max(0, ...events.map(event => event.time + event.duration));
			const formatTime = seconds => `${Math.floor(seconds / 60)}:${String(Math.floor(seconds % 60)).padStart(2, '0')}`;
			let cursor = 0;
			duration.textContent = formatTime(total);
			const setProgress = time => {
				cursor = Math.max(0, Math.min(total, time));
				playButton.style.setProperty('--abc-progress', `${total ? cursor / total * 100 : 0}%`);
				const label = formatTime(cursor);
				if (currentTime.textContent !== label) currentTime.textContent = label;
			};
			setProgress(0);
			const hits = Array.from(score.querySelectorAll('.abc-hit'));
			const nodes = new Set();
			let frame = 0, generation = 0, origin = 0, index = 0, ending = 0;
			let highlighted = '';
			const highlight = positions => {
				const key = Array.from(positions).join(',');
				if (key === highlighted) return;
				highlighted = key;
				hits.forEach(hit => hit.classList.toggle('is-playing', positions.has(Number(hit.dataset.start))));
			};
			const player = { score, stop: () => {
				generation++;
				if (pendingClick?.player === player) cancelPendingClick();
				clearTimeout(frame);
				for (const node of nodes) { node.source.stop(); node.source.disconnect(); node.gain.disconnect(); }
				nodes.clear();
				highlight(new Set());
				playButton.disabled = false;
				setPlaying(false);
				if (active === player) active = null;
			} };
			players.add(player);
			const play = async (position, preview = false, seekTime) => {
				cancelPendingClick();
				if (!events.length) { playButton.title = '乐谱没有可播放的音符'; return; }
				if (active) active.stop();
				player.stop();
				active = player;
				const token = generation;
				setPlaying(true);
				playButton.disabled = false;

				try {
					await unlockAudio();
					if (token !== generation) return;
					const piano = await loadPiano(score.dataset.piano);
					if (token !== generation) return;
					// The first occurrence of a source position is used for repeated passages.
					const from = preview ? 0 : seekTime ?? (position === undefined ? 0 : seeks[position]);
					if (!Number.isFinite(from)) { player.stop(); return; }
					const sequence = preview ? previews?.[position] || events.filter(event => event.start === position && event.time === seeks[position]).map(event => ({ ...event, time: 0 })) : events.filter(event => event.time + event.duration > from + 1e-6).map(event => ({ ...event, time: Math.max(from, event.time), duration: event.duration - Math.max(0, from - event.time) }));
					index = 0;
					origin = context.currentTime + .05 - from;
					if (!sequence.length) { player.stop(); return; }
					ending = Math.max(...sequence.map(event => event.time + event.duration));
					playButton.disabled = false;

					const tick = () => {
						if (token !== generation) return;
						const now = context.currentTime - origin;
						if (!preview) setProgress(now);
						while (index < sequence.length && sequence[index].time <= now + 1.2) {
							const event = sequence[index++];
							if (event.time + event.duration <= now) continue;
							const zone = piano.find(zone => event.pitch >= zone.low && event.pitch < zone.high + 1);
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
						highlight(new Set(sequence.filter(event => event.time >= from && event.time <= now && event.time + event.duration > now).map(event => event.start)));
						if (now >= ending + Math.max(...piano.map(zone => zone.release)) + .05) { player.stop(); return; }
						frame = setTimeout(tick, 50);
					};
					tick();
				} catch (error) { if (token === generation) { player.stop(); playButton.title = '播放失败：' + error.message; } }
			};
			playButton.addEventListener('click', () => {
				if (active === player) { player.stop(); }
				else play(undefined, false, cursor >= total ? 0 : cursor);
			});
			const select = hit => {
				const start = Number(hit.dataset.start), end = Number(hit.dataset.end);
				hits.forEach(item => item.classList.toggle('is-selected', item === hit));
				score.dispatchEvent(new CustomEvent('abc-select', { bubbles: true, detail: { start, end } }));
				return start;
			};
			score.addEventListener('click', event => {
				const hit = event.target.closest('.abc-hit');
				if (!hit) return;
				cancelPendingClick();
				const start = select(hit);
				if (event.detail > 1) return;
				if (active) active.stop();
				// Unlock audio in the user gesture, before waiting to distinguish
				// a single click from the first click of a double click.
				try { unlockAudio().catch(error => { playButton.title = '播放失败：' + error.message; }); }
				catch (error) { playButton.title = '播放失败：' + error.message; return; }
				active = player;
				pendingClick = { player, timer: setTimeout(() => {
					pendingClick = null;
					play(start, true);
				}, 250) };
			});
			score.addEventListener('dblclick', event => {
				const hit = event.target.closest('.abc-hit');
				if (!hit) return;
				event.preventDefault();
				cancelPendingClick();
				play(select(hit));
			});
			score.addEventListener('keydown', event => {
				if (event.target.matches('.abc-hit') && ['Enter', ' '].includes(event.key)) { event.preventDefault(); play(select(event.target), !event.shiftKey); }
			});
			score.querySelector('.abc-controls').hidden = false;
			playButton.disabled = !events.length;
		});
	};
	if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', initialize, { once: true });
	else initialize();
	new MutationObserver(initialize).observe(document.documentElement, { childList: true, subtree: true });
	window.addEventListener('pagehide', () => { cancelPendingClick(); active?.stop(); });
})();
