// finds a man page by the start of its name, then by any part of it. the index
// is one file for each first letter
(() => {
	const input = document.getElementById("find");
	const found = document.getElementById("found");
	const shards = {};
	const most = 40;
	let chosen = 0;
	// the 404 page has no search
	if (!input) return;
	input.hidden = false;
	document.addEventListener("keydown", e => {
		if (e.key !== "/" || e.target === input || e.ctrlKey || e.metaKey || e.altKey) return;
		e.preventDefault();
		input.focus();
	});

	const shard = name => /[a-z0-9]/.test(name[0]) ? name[0] : "_";
	const load = key => shards[key] ??= fetch("/search/" + key + ".json").then(r => r.ok ? r.json() : []);

	const show = entries => {
		found.replaceChildren(...entries.map(([name, section, system, url]) => {
			const item = document.createElement("li");
			const a = item.appendChild(document.createElement("a"));
			a.href = url;
			a.textContent = name + "(" + section + ")";
			a.appendChild(document.createElement("small")).textContent = system;
			return item;
		}));
		found.hidden = entries.length === 0;
		chosen = 0;
		found.children[0]?.classList.add("chosen");
	};

	const search = async () => {
		const typed = input.value.trim().toLowerCase();
		const [, name, section] = typed.match(/^(\S+?)\s*(?:\((\w*)\)?)?$/) || [];
		if (!name) return show([]);
		const entries = await load(shard(name));
		if (input.value.trim().toLowerCase() !== typed) return;
		const ranked = [];
		for (const e of entries) {
			const n = e[0].toLowerCase();
			if (section && !e[1].startsWith(section)) continue;
			const rank = n === name ? 0 : n.startsWith(name) ? 1 : n.includes(name) ? 2 : -1;
			if (rank >= 0) ranked.push([rank, n.length, e]);
		}
		ranked.sort((a, b) => a[0] - b[0] || a[1] - b[1]);
		show(ranked.slice(0, most).map(r => r[2]));
	};

	input.addEventListener("input", search);
	input.addEventListener("keydown", e => {
		const items = found.children;
		if (e.key === "Escape") return show([]);
		if (e.key === "Enter" && items[chosen]) return items[chosen].firstChild.click();
		if (e.key !== "ArrowDown" && e.key !== "ArrowUp") return;
		e.preventDefault();
		items[chosen]?.classList.remove("chosen");
		chosen = Math.max(0, Math.min(items.length - 1, chosen + (e.key === "ArrowDown" ? 1 : -1)));
		items[chosen]?.classList.add("chosen");
		items[chosen]?.scrollIntoView({ block: "nearest" });
	});
})();
