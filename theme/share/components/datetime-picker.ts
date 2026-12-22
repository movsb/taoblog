class DateTimePicker {
	declare _dialog: HTMLDialogElement;
	declare _form: HTMLFormElement;
	declare _tzSelect: HTMLSelectElement;
	declare _table: HTMLTableElement;
	declare _year: HTMLSelectElement;
	declare _month: HTMLSelectElement;
	declare _time: HTMLInputElement;
	declare _confirm: Function;
	declare _curYear: number;
	declare _curMonth: number;
	declare _curDay: number;
	declare _curHour: number;
	declare _curMinute: number;
	declare _curSecond: number;
	declare _curTZ: string;
	declare _prevActive: HTMLTableCellElement | null;

	/**
	 *
	 * @param {HTMLElement} anchor 相对位置的元素。
	 * @param {number} ts Unix秒数。
	 * @param {string} tz 时区字符串，如 "Asia/Shanghai"。默认为浏览器时区。
	 * @param {function} confirm
	 */
	constructor(anchor: HTMLElement, ts: number, tz: string, confirm: Function) {
		const outer = document.createElement('div');
		outer.innerHTML = DateTimePicker._template;
		this._dialog = outer.querySelector<HTMLDialogElement>('dialog')!;
		this._dialog.remove();

		/** @type {HTMLFormElement} */
		this._form = this._dialog.querySelector<HTMLFormElement>('form')!;
		/** @type {HTMLSelectElement} */
		this._tzSelect = (this._form.querySelector<HTMLElement>('.tz')! as HTMLSelectElement);
		/** @type {HTMLTableElement} */
		this._table = (this._form.querySelector<HTMLElement>('table')! as HTMLTableElement);
		/** @type {HTMLSelectElement} */
		this._year = this._form.querySelector<HTMLSelectElement>('select.year')!;
		/** @type {HTMLSelectElement} */
		this._month = this._form.querySelector<HTMLSelectElement>('select.month')!;
		/** @type {HTMLInputElement} */
		this._time = (this._form.querySelector<HTMLElement>('.time')! as HTMLInputElement);

		this._confirm = confirm;

		// 4 digits
		this._curYear = 0;
		// [1,12]
		this._curMonth = 0;
		this._curDay = 0;
		// [0,23]
		this._curHour = 0;
		this._curMinute = 0;
		this._curSecond = 0;
		this._curTZ = '';

		/** @type {HTMLTableCellElement|null} */
		this._prevActive = null;

		this._initTimezones();
		this._handleEvents();

		if(!ts) { ts = new Date().getTime()/1000; }
		if(!tz) { tz = Intl.DateTimeFormat().resolvedOptions().timeZone; }

		const t = new Date(ts*1000);

		this._setDate(t.getFullYear(), t.getMonth()+1, t.getDate());
		this._setTime(ts, tz);

		document.body.appendChild(this._dialog);

		this._dialog.inert = true;
		this._dialog.showModal();
		requestAnimationFrame(()=>{
			this._dialog.inert = false;
		});

		// 显示之前拿不到位置。
		this._placeAnchor(anchor);
	}

	get value() {
		const d = new Date(this._curYear, this._curMonth-1, this._curDay, this._curHour, this._curMinute, this._curSecond);
		return {unix: d.getTime()/1000, timezone: this._curTZ};
	}

	/**
	 *
	 * @param {HTMLElement} anchor
	 */
	_placeAnchor(anchor: HTMLElement) {
		const r = anchor.getBoundingClientRect();
		const d = this._dialog.getBoundingClientRect();
		const left = r.left;
		let top = r.bottom + 5;
		if(top + d.height > window.innerHeight) {
			top = r.top - 5 - d.height;
		}
		this._dialog.style.left = `${left}px`;
		this._dialog.style.top = `${top}px`;
	}

	_handleEvents() {
		this._table.addEventListener('click', (e: PointerEvent)=>{
			/** @type {HTMLElement} */
			const target = (e.target as HTMLElement) as HTMLElement;
			if(target.tagName == 'TD') {
				this._selectDay(+(target.dataset.day)!);
			}
		});

		this._year.addEventListener('change', ()=>{
			this._setDate(+this._year.value, this._curMonth, this._curDay);
		});

		this._month.addEventListener('change', ()=>{
			this._setDate(this._curYear, +this._month.value, this._curDay);
		});

		this._form.querySelector<HTMLElement>('.now')!.addEventListener('click', (e: Event)=>{
			e.preventDefault();
			e.stopPropagation();
			const t = new Date();
			const z = Intl.DateTimeFormat().resolvedOptions().timeZone;
			this._setDate(t.getFullYear(), t.getMonth()+1, t.getDate());
			this._setTime(t.getTime()/1000, z);
		});

		this._dialog.addEventListener('click', (e: PointerEvent) => {
			/** @type {HTMLDialogElement} */
			const target = (e.target as HTMLElement) as HTMLDialogElement;
			if(target != this._dialog) { return; }

			const r = this._dialog.getBoundingClientRect();
			if(e.clientX < r.left || e.clientX > r.right || e.clientY < r.top || e.clientY > r.bottom) {
				this.close();
			}
		});

		this._time.addEventListener('change', ()=>{
			/** @type {Date} */
			const totalSeconds = Math.floor(this._time.valueAsNumber/1000);
			this._curHour = Math.floor(totalSeconds / 3600);
			this._curMinute = Math.floor((totalSeconds % 3600) / 60);
			this._curSecond = totalSeconds % 60;
		});

		this._tzSelect.addEventListener('change', ()=>{
			this._curTZ = this._tzSelect.value;
		});
	}

	close() {
		if(this._confirm) {
			this._confirm(this.value);
		}
		this._dialog.close();
		this._dialog.remove();
	}

	_setDate(year: any, month: any, day: any) {
		const maxDays = new Date(year, month-1+1, 0).getDate();
		const t = new Date(year, month-1, Math.min(maxDays, day));
		this._buildTable(t.getTime()/1000);
		this._selectDay(t.getDate());
	}

	_setTime(ts: any, tz: any) {
		/** @type {HTMLOptionElement|null} */
		const opt = this._tzSelect.querySelector<HTMLElement>(`option[data-name="${tz}"`)! as HTMLOptionElement;
		if(opt) {
			opt.selected = true;
		}
		this._curTZ = tz;

		const d = new Date(ts*1000);
		const h = d.getHours();
		const m = d.getMinutes();
		const hs = h<10 ? h.toString().padStart(2,'0') : h.toString();
		const ms = m<10 ? m.toString().padStart(2,'0') : m.toString();
		this._time.value = `${hs}:${ms}`;
		this._curHour = h;
		this._curMinute = m;
		this._curSecond = d.getSeconds();
	}

	_selectDay(n: any) {
		const active = this._table.querySelector<HTMLElement>(`td[data-day="${n}"]`)!;
		if(!active) {return;}

		if(this._prevActive) {
			this._prevActive.classList.remove('active');
		}

		active.classList.add('active');
		this._prevActive = active as HTMLTableCellElement;

		this._curDay = n;
	}

	_initTimezones() {
		Intl.supportedValuesOf('timeZone').forEach((z: string) => {
			const opt = document.createElement('option');
			opt.textContent = z;
			opt.dataset.name = String(z);
			this._tzSelect.add(opt);
		});
	}

	_buildTable(ts: any) {
		const now = new Date(ts*1000);

		// 月份没变，不需要重建。
		if(now.getFullYear() == this._curYear && now.getMonth()+1==this._curMonth) {
			return;
		}

		// 清空所有已有日期。
		while(this._table.rows.length>1) {
			this._table.rows[this._table.rows.length-1].remove();
		}

		// 取得当月1号是周几，来决定第一行空几个格子。
		let firstDayOfWeek = new Date(now.getFullYear(), now.getMonth(), 1).getDay();
		if(firstDayOfWeek==0) {firstDayOfWeek = 7;}

		let tr = this._table.insertRow();
		for(let i=1; i<firstDayOfWeek; i++) {
			tr.insertCell();
		}

		// 本月某天是周几，[1,7]。
		const dayOfWeek = (day: any) => (day-1+firstDayOfWeek) % 7 || 7;

		// 当月有多少天，就插入多少个格子。
		const daysOfMonth = new Date(now.getFullYear(), now.getMonth()+1,0).getDate();
		for(let i=1; i<=daysOfMonth; i++) {
			const td = tr.insertCell();
			td.textContent = `${i}`;
			td.dataset.day = String(i);
			// 每7天换一行，但最后一天不需要换行。
			if(dayOfWeek(i) == 7 && i != daysOfMonth) {
				tr = this._table.insertRow();
			}
		}

		// 最后一行填充空格子，保持表格整齐。
		for(let i=daysOfMonth+1; dayOfWeek(i) != 1; i++) {
			tr.insertCell();
		}

		this._curYear = now.getFullYear();
		const y = this._year.querySelector<HTMLElement>(`option[data-year="${this._curYear}"]`)!
		if(!y) {
			this._year.textContent = '';
			const now = new Date();
			for(let n=now.getFullYear(); n >= 1990; n--) {
				const opt = document.createElement('option');
				opt.textContent = `${n}`;
				opt.dataset.year = String(n);
				this._year.add(opt);
			}
		}
		(this._year.querySelector<HTMLElement>(`option[data-year="${this._curYear}"]`)! as HTMLOptionElement).selected = true;
		this._curMonth = now.getMonth()+1;
		const m = this._month.querySelector<HTMLElement>(`option[data-month="${this._curMonth}"]`)!
		if(!m) {
			this._month.textContent = '';
			for(let i=1; i<=12;i++) {
				const opt = document.createElement('option');
				let s = i.toString();
				if(i<10) s = s.padStart(2,'0');
				opt.textContent = `${s}`;
				opt.dataset.month = String(i);
				this._month.add(opt);
			}
		}
		(this._month.querySelector<HTMLElement>(`option[data-month="${this._curMonth}"]`)! as HTMLOptionElement).selected = true;
	}

	static _template = `
<dialog class="datetime-picker">
	<form autocomplete="off" method="dialog">
		<div style="display: flex; justify-content: space-between;">
			<div>
				日期：
				<select class="year"></select>
				<select class="month"></select>
			</div>
			<button class="now">现在</button>
		</div>
		<div>
			<table style="width: 100%; border: 1px solid lightgray;">
				<tr><th>一</th><th>二</th><th>三</th><th>四</th><th>五</th><th>六</th><th>日</th></tr>
			</table>
		</div>
		<div style="display: flex; justify-content: space-between; gap: 5px; align-items: center;">
			时间：<input type="time" class="time"><select class="tz"></select>
		</div>
	</form>
</dialog>`;
}
