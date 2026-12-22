(function() {
	let svg = '', errors: any[] = [];
	const abc = new abc2svg.Abc({
		img_out: (value: any) => { svg += value; },
		errmsg: (value: any) => { errors.push(value); },
		read_file: () => undefined,
		anno_stop: (type: any, start: any, end: any, x: any, y: any, width: any, height: any) => {
			if (!['note'].includes(type)) return;
			abc.out_svg('<rect class="music-hit" data-start="' + start + '" data-end="' + end + '" tabindex="0" role="button" x="');
			abc.out_sxsy(x, '" y="', y);
			abc.out_svg('" width="' + width.toFixed(2) + '" height="' + height.toFixed(2) + '"/>');
		}
	});
	// Reuse the core's fixed font through a cached resource instead of embedding
	// the same Base64 data in every SVG block. Keep versioned family names unique.
	abc.cfmt().musicfont.name = fontFamily;
	abc.cfmt().musicfont.src = 'url("' + fontURL + '") format("truetype")';
	abc.tosvg('settings', '%%fullsvg ' + prefix + '\n%%pagewidth 850\n%%leftmargin 0\n%%rightmargin 0\n%%topspace 0\n');
	abc.tosvg('score.abc', source);
	// abc2svg scopes text to its unique font class but leaves the tspan branch
	// global. Preserved SVG indentation then becomes visible line breaks in
	// other renderers, including Verovio's metronome and fingering text.
	svg = svg.replace(/(\.[\w-]+) text,tspan\{white-space:pre\}/g, '$1 text,$1 tspan{white-space:pre}');
	// Article-scoped selectors cannot cross a <use> shadow-tree boundary.
	// Style the staff-line reference itself so its cloned path inherits stroke.
	svg = svg.replace(/<use (?=[^>]*(?:xlink:)?href="#stdef)/g, '<use class="slW" ');
	if (errors.length) throw new Error(errors.join('\n'));
	if (!svg.includes('<svg')) throw new Error('没有可渲染的乐谱');
	let events: any[] = [], seeks: Record<string, any> = {}, previews: Record<string, any> = {}, offset = 0;
	for (const tune of abc.tunes) {
		ToAudio().add(tune[0], tune[1], tune[3]);
		const addPreview = (symbol: any) => {
			if (!symbol.notes) return;
			previews[symbol.istart] = symbol.notes.filter((note: any) => !note.noplay).map((note: any) => ({
				start: symbol.istart, time: 0, pitch: note.midi,
				duration: Math.max(.05, symbol.pdur || .25)
			}));
		};
		for (let symbol = tune[0]; symbol; symbol = symbol.ts_next) {
			if (symbol.type === abc2svg.C.NOTE) addPreview(symbol);
			if (symbol.type === abc2svg.C.GRACE) {
				for (let grace = symbol.extra; grace; grace = grace.next) addPreview(grace);
			}
		}
		const sequence: any[] = [];
		// Drive the official playback sequencer synchronously, collecting notes
		// instead of sending them to an audio device. No timers or DOM are needed.
		abc2svg.play_next({
			conf: { speed: 1 }, tgen: Infinity, get_time: () => 0,
			s_cur: tune[0], s_end: null, repn: false, repv: 0,
			v_c: [], c_i: [],
			midi_ctrl: () => {}, midi_prog: () => {},
			note_run: (player: any, symbol: any, pitch: any, time: any, duration: any) => {
				if (sequence.length >= 20000 || time > 1800) throw new Error('乐谱播放长度超出限制');
				if (![time, pitch, duration].every(Number.isFinite)) throw new Error('无效的播放数据');
				sequence.push({ start: symbol.istart, time, pitch, duration });
			}
		});
		if (!sequence.length) continue;
		const beginning = Math.min(...sequence.map((event: any) => event.time));
		for (const event of sequence) {
			event.time += offset - beginning;
			if (seeks[event.start] === undefined) seeks[event.start] = event.time;
			events.push(event);
		}
		// Tied continuation notes do not create new sound events. Locate them
		// within their original sustained sound so they remain valid seek targets.
		for (let symbol = tune[0]; symbol; symbol = symbol.ts_next) {
			if (symbol.type !== abc2svg.C.NOTE || seeks[symbol.istart] !== undefined) continue;
			for (let note of symbol.notes) {
				if (!note.tie_s) continue;
				while (note.tie_s) note = note.tie_s;
				if (note.s && seeks[note.s.istart] !== undefined) {
					seeks[symbol.istart] = seeks[note.s.istart] + symbol.ptim - note.s.ptim;
					break;
				}
			}
		}
		offset = Math.max(...events.map((event: any) => event.time + event.duration)) + .5;
	}
	events.sort((a: any, b: any) => a.time - b.time);
	if (events.length > 20000 || offset > 1800) throw new Error('乐谱播放长度超出限制');
	return JSON.stringify({ svg, events, seeks, previews });
})();
