document.addEventListener('DOMContentLoaded', () => {
	document.querySelectorAll('[data-theme-switch]').forEach(button => {
		button.addEventListener('click', async () => {
			button.disabled = true;
			try {
				const response = await fetch('/v3/configs', {
					method: 'PATCH',
					headers: {'Content-Type': 'application/json'},
					body: JSON.stringify({
						path: 'theme.name',
						yaml: button.dataset.themeSwitch === 'paper' ? 'blog' : 'paper',
					}),
				});
				if (!response.ok) throw new Error(await response.text());
				location.reload();
			} catch (error) {
				button.disabled = false;
				alert('切换主题失败：' + error.message);
			}
		});
	});
}, {once: true});
