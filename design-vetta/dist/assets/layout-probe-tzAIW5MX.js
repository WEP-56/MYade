function h(e,n=1){const o=e.filter(t=>(t.width??1)>0&&(t.height??1)>0&&Number.isFinite(t.top)).map(t=>t.top).sort((t,i)=>t-i);let s=0,l=null;for(const t of o)(l===null||t-l>n)&&(s+=1,l=t);return s}function u(e){return e==="normal"||e==="stretch"||e==="flex-start"}const f=`(() => {
	const MAX = 3;
	const out = [];
	const counts = {};
	const push = (rule, el, detail) => {
		counts[rule] = (counts[rule] || 0) + 1;
		if (counts[rule] > MAX) return;
		let node = el;
		let source = null;
		while (node && !source) {
			source = node.getAttribute && node.getAttribute("data-vetd-source");
			node = node.parentElement;
		}
		const text = (el.textContent || "").trim().slice(0, 40);
		out.push({ rule, source: source || null, detail, text });
	};
	const safe = (fn) => { try { fn(); } catch {} };
	// 「这个属性画了东西」必须是肯定的判断：读不到的属性是 undefined，拿它去和 "none"
	// 比不等会得到真，把一个空图标当成画好了的。
	const paints = (value) => typeof value === "string" && value !== "" && value !== "none";
	const root = document.body;
	if (!root) return [];

	const shared = window.__vetdProbeCache && window.__vetdProbeCache.root === root
		? window.__vetdProbeCache
		: (() => {
			const next = { root, all: root.querySelectorAll("*"), styles: new WeakMap(), rects: new WeakMap() };
			window.__vetdProbeCache = next;
			Promise.resolve().then(() => {
				if (window.__vetdProbeCache === next) window.__vetdProbeCache = null;
			});
			return next;
		})();
	const all = shared.all;
	const styleCache = shared.styles;
	const rectCache = shared.rects;
	const getStyle = (el) => {
		let s = styleCache.get(el);
		if (!s) {
			s = getComputedStyle(el);
			styleCache.set(el, s);
		}
		return s;
	};
	const getRect = (el) => {
		let r = rectCache.get(el);
		if (!r) {
			r = el.getBoundingClientRect();
			rectCache.set(el, r);
		}
		return r;
	};
	const WRAP_SELECTOR = 'button, th, label, [role="tab"], [role="button"], nav a';

	for (let i = 0; i < all.length; i += 1) {
		const el = all[i];
		const cls = (el.getAttribute && el.getAttribute("class")) || "";

		// 图标位没有任何图形。
		if (cls.indexOf("icon-[") !== -1) {
			safe(() => {
				const style = getStyle(el);
				if (paints(style.maskImage) || paints(style.webkitMaskImage) || paints(style.backgroundImage)) return;
				const token = cls.split(/\\s+/).find((c) => c.indexOf("icon-[") === 0) || "";
				push("icon-missing", el, token);
			});
		}

		// bg-<token> 写了却没上色。
		if (cls.indexOf("bg-") !== -1) {
			safe(() => {
				const token = (cls.split(/\\s+/).find((c) => /^bg-[a-z][a-z-]*$/.test(c)) || "").slice(3);
				if (!token || token === "transparent" || token === "inherit" || token === "current" || token === "none") return;
				const style = getStyle(el);
				if (paints(style.backgroundImage)) return;
				const bg = style.backgroundColor;
				if (typeof bg !== "string" || bg === "") return;
				if (bg !== "rgba(0, 0, 0, 0)" && bg !== "transparent") return;
				push("bg-token-undefined", el, "bg-" + token);
			});
		}

		// 文字真的被容器裁掉了。只认 overflow 明确藏起来的情况。
		if (el.firstChild && el.children.length === 0) {
			safe(() => {
				const style = getStyle(el);
				const clipsX = style.overflowX === "hidden" || style.overflowX === "clip";
				const clipsY = style.overflowY === "hidden" || style.overflowY === "clip";
				const overX = clipsX && el.scrollWidth > el.clientWidth + 1;
				const overY = clipsY && el.scrollHeight > el.clientHeight + 1;
				if (!overX && !overY) return;
				if (style.textOverflow === "ellipsis") return;
				const by = overX ? el.scrollWidth - el.clientWidth : el.scrollHeight - el.clientHeight;
				push("text-clipped", el, (overX ? "horizontally" : "vertically") + " by " + by + "px");
			});
		}

		// 短文本控件排到了第二行。
		if (el.matches && el.matches(WRAP_SELECTOR)) {
			safe(() => {
				const style = getStyle(el);
				if (style.whiteSpace === "nowrap" || style.whiteSpace === "pre" || style.whiteSpace === "pre-wrap") return;
				const tops = [];
				const walker = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
				let node = walker.nextNode();
				while (node) {
					if ((node.textContent || "").trim()) {
						const range = document.createRange();
						range.selectNodeContents(node);
						for (const rect of range.getClientRects()) {
							if (rect.width > 0 && rect.height > 0) tops.push(rect.top);
						}
						range.detach && range.detach();
					}
					node = walker.nextNode();
				}
				tops.sort((a, b) => a - b);
				let lines = 0;
				let lastTop = null;
				for (const top of tops) {
					if (lastTop === null || top - lastTop > 1) {
						lines += 1;
						lastTop = top;
					}
				}
				if (lines > 1) push("unintended-wrap", el, "renders on " + lines + " lines");
			});
		}

		// 只检查声明为顶部/拉伸对齐的行，每个子元素只量一次 getBoundingClientRect()。
		if (el.children.length >= 2) {
			safe(() => {
				const style = getStyle(el);
				if (style.display !== "flex" && style.display !== "inline-flex") return;
				if (style.flexDirection !== "row") return;
				if (style.alignItems !== "normal" && style.alignItems !== "stretch" && style.alignItems !== "flex-start") return;
				let visibleCount = 0;
				let min = Infinity;
				let max = -Infinity;
				for (let j = 0; j < el.children.length; j += 1) {
					const r = getRect(el.children[j]);
					if (r.width <= 0 || r.height <= 0) continue;
					visibleCount += 1;
					if (r.top < min) min = r.top;
					if (r.top > max) max = r.top;
				}
				if (visibleCount < 2) return;
				const delta = max - min;
				if (delta <= ${.5} || delta > 4) return;
				push("edge-misaligned", el, "children top edges differ by " + delta.toFixed(1) + "px");
			});
		}
	}

	return out;
})()`,c={"icon-missing":e=>`Icon slot renders nothing — \`${e.detail}\` produced no mask-image, so the element occupies space with no glyph in it. The class name resolved to no CSS: check the icon set is one of the installed ones and that the glyph name exists in it. The source reads fine either way, which is why this only shows up in the rendering.`,"bg-token-undefined":e=>`\`${e.detail}\` produced no background — the element measured fully transparent, so Tailwind emitted no CSS for that class. The theme token behind it is not defined in theme.css \`@theme\`: add \`--color-${e.detail.slice(3)}\` there, or use a token that exists. The source reads fine either way, which is why this only shows up in the rendering.`,"text-clipped":e=>`Text is clipped ${e.detail} by a container with overflow hidden${e.text?` — "${e.text}"`:""}. Widen the container, shorten the copy, or add \`truncate\` if cutting it off is intended. Shrinking the font is the wrong fix — it breaks the type scale to hide a layout problem.`,"unintended-wrap":e=>`Control ${e.detail}${e.text?` — "${e.text}"`:""}. Buttons, tabs, table headers and labels are sized for one line; CJK copy is wider than the English a container was sized for. Fix in this order: shorten the copy, widen the container, or \`whitespace-nowrap\` plus \`truncate\` where clipping is acceptable.`,"edge-misaligned":e=>`Top-aligned row is misaligned — ${e.detail}. The row declares top/stretch alignment, but one child starts lower than the others; check child margin or padding before changing the row alignment.`};function a(e){if(typeof e!="object"||e===null)return!1;const n=e;return typeof n.rule=="string"&&typeof n.detail=="string"&&typeof n.text=="string"&&(n.source===null||typeof n.source=="string")}function d(e,n){if(e===null)return{file:n,line:null};const o=e.lastIndexOf(":");if(o<0)return{file:e,line:null};const s=Number.parseInt(e.slice(o+1),10);return Number.isFinite(s)?{file:e.slice(0,o),line:s}:{file:e,line:null}}function p(e,n){if(!Array.isArray(e))return[];const o=`frames/${n}.tsx`,s=[];for(const l of e){if(!a(l))continue;const t=c[l.rule];if(!t)continue;const{file:i,line:r}=d(l.source,o);i===o&&s.push({file:i,line:r,rule:l.rule,message:t(l)})}return s}export{f as LAYOUT_PROBE_SCRIPT,h as countTextLineBands,p as layoutIssues,u as shouldCheckTopAlignment};
