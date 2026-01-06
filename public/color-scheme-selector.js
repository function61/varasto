(() => {
	const preference = window.matchMedia('(prefers-color-scheme: dark)');
	const updateTheme = () => {
		document.documentElement.setAttribute('data-bs-theme', preference.matches ? 'dark' : 'light');
	};
	updateTheme();
	preference.addEventListener('change', updateTheme);
})();
