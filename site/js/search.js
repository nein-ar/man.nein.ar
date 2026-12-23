// the index is large, so it is fetched only once somebody types
(() => {
    const input = document.getElementById('q');
    const hits = document.getElementById('hits');
    const packages = document.getElementById('packages');
    const limit = 100;
    let index = null;

    const show = () => {
        const q = input.value.trim().toLowerCase();
        packages.hidden = q !== '';
        hits.replaceChildren();
        if (q === '' || index === null) return;

        // exact names first, then prefixes, then the rest
        const rank = e => {
            const name = e.name.toLowerCase();
            return name === q ? 0 : name.startsWith(q) ? 1 : name.includes(q) ? 2 : 3;
        };
        index.map(e => [rank(e), e])
            .filter(([r]) => r < 3)
            .sort((a, b) => a[0] - b[0] || a[1].name.localeCompare(b[1].name))
            .slice(0, limit)
            .forEach(([, e]) => {
                const item = document.createElement('li');
                const link = document.createElement('a');
                link.href = e.url;
                link.textContent = `${e.name}(${e.section})`;
                item.append(link, ` ${e.pkg}`);
                hits.append(item);
            });
        if (!hits.firstChild) hits.textContent = 'nothing by that name';
    };

    let loading = false;
    input.addEventListener('input', () => {
        if (index === null && !loading) {
            loading = true;
            hits.textContent = 'loading the index';
            fetch('/search.json')
                .then(r => r.json())
                .then(data => { index = data; show(); })
                .catch(err => { loading = false; hits.textContent = `cannot load the index: ${err}`; });
            return;
        }
        show();
    });
})();
