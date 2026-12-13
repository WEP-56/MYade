const b=`(() => {
	const MAX = 3;
	const out = [];
	const counts = {};
	const push = (rule, el, detail, value) => {
		counts[rule] = (counts[rule] || 0) + 1;
		if (counts[rule] > MAX) return;
		let node = el;
		let source = null;
		while (node && !source) {
			source = node.getAttribute && node.getAttribute("data-vetd-source");
			node = node.parentElement;
		}
		// 整页级的发现（字体数）挂在 body 上，带回整页文字只是噪音。
		const text = el && el !== document.body && el.textContent ? el.textContent.trim().slice(0, 40) : "";
		out.push({ rule, source: source || null, detail, text, value: typeof value === "number" ? value : null });
	};
	const safe = (fn) => { try { fn(); } catch {} };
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
	const inside = (el, selector) => !!(el.closest && el.closest(selector));
	const CODE = "pre, code, kbd, samp";
	const FLOATING = '[role="dialog"], [role="menu"], [role="listbox"], [role="tooltip"], dialog';
	// 有自己文字的叶子元素：只量真正显示文字的那一层，父元素的 font-size 不代表读到的字。
	const ownText = (el) => {
		for (const child of el.childNodes) if (child.nodeType === 3 && (child.textContent || "").trim()) return true;
		return false;
	};

	const families = new Map();
	const tiles = [];
	const fakes = [];
	let pictures = 0;

	for (let i = 0; i < all.length; i += 1) {
		const el = all[i];
		let style;
		try { style = getStyle(el); } catch { continue; }
		const bg = style.backgroundImage || "";
		const hasGradient = bg !== "" && bg !== "none" && /gradient\\(/.test(bg);
		const tag = el.tagName;

		if (hasGradient) {
			safe(() => {
				const clip = style.webkitBackgroundClip || style.backgroundClip || "";
				if (clip === "text") {
					push("tell-gradient-text", el, bg.slice(0, 60));
				} else {
					const r = getRect(el);
					if (r.width * r.height >= 1600 && !(el.parentElement && el.parentElement.querySelector("img, video"))) {
						push("tell-gradient", el, bg.slice(0, 60));
					}
				}
			});
			// 假图片位：一块渐变里放一个图标充当海报、封面或缩略图。嵌套时报最里层。
			safe(() => {
				const r = getRect(el);
				if (r.width < 64 || r.height < 64) return;
				if (r.width > window.innerWidth * 0.95 && r.height > window.innerHeight * 0.5) return;
				if (el.querySelector("img, video, picture, canvas")) return;
				if (!el.querySelector('[class*="icon-["], svg')) return;
				const t = (el.textContent || "").trim();
				if (t.length > 40) return;
				// 1.586:1 带文字的渐变面是一张卡（银行卡、礼品卡），是物件不是图片位。
				if (Math.abs(r.width / r.height - 1.586) < 0.1 && t.length > 0) return;
				fakes.push(el);
			});
		}

		safe(() => {
			const shadow = style.boxShadow || "";
			if (!shadow || shadow === "none") return;
			if (style.position === "fixed" || style.position === "absolute" || style.position === "sticky") return;
			if (inside(el, FLOATING)) return;
			// 逐层拆：focus ring 之类 blur 为 0 的不算投影。取最大 blur 与最大 alpha。
			let blur = 0;
			let alpha = 0;
			for (const layer of shadow.split(/,(?![^(]*\\))/)) {
				if (/inset/.test(layer)) continue;
				const lengths = (layer.replace(/rgba?\\([^)]*\\)/g, "").match(/-?\\d*\\.?\\d+px/g) || []).map(parseFloat);
				const layerBlur = lengths[2] || 0;
				const a = /rgba\\([^)]*,\\s*([\\d.]+)\\)/.exec(layer);
				if (layerBlur > blur) blur = layerBlur;
				const layerAlpha = a ? parseFloat(a[1]) : 1;
				if (layerBlur > 0 && layerAlpha > alpha) alpha = layerAlpha;
			}
			if (blur > 0) push("tell-shadow", el, shadow.slice(0, 60), alpha);
		});

		safe(() => {
			const filter = style.backdropFilter || style.webkitBackdropFilter || "";
			if (filter && filter !== "none" && /blur\\(/.test(filter)) push("tell-glass", el, filter);
		});

		if (ownText(el)) {
			safe(() => {
				const r = getRect(el);
				if (r.width <= 0 || r.height <= 0) return;
				const size = parseFloat(style.fontSize) || 0;
				const text = (el.textContent || "").trim();
				if (size > 0 && size <= 14) {
					const tracking = parseFloat(style.letterSpacing) || 0;
					if (tracking >= size * 0.05) {
						const caps = style.textTransform === "uppercase" || (/[A-Z]{3}/.test(text) && text === text.toUpperCase());
						if (caps && !inside(el, CODE)) {
							push("tell-micro-label", el, size + "px, tracking " + tracking.toFixed(1) + "px", size);
						}
					}
				}
				if (size > 0 && size < 13) push("tell-small-text", el, size + "px", size);
				const family = (style.fontFamily || "").split(",")[0].trim().replace(/^["']|["']$/g, "");
				if (family) {
					const mono = /mono|courier|menlo|consolas|monospace/i.test(family);
					if (mono) {
						if (!inside(el, CODE) && !inside(el, "[data-ui]")) push("tell-mono", el, family);
					} else {
						families.set(family, (families.get(family) || 0) + 1);
					}
				}
				// 只认默认按表情渲染的字符：© ® ™、箭头这类文字符号不算。
				const found = text.match(/\\p{Emoji_Presentation}/u);
				if (found) push("tell-emoji", el, found[0]);
			});
		}

		if (tag === "H1" || tag === "H2" || tag === "H3") {
			safe(() => {
				const size = parseFloat(style.fontSize) || 0;
				if (size < 32) return;
				const r = getRect(el);
				if (r.width <= 0 || r.height <= 0) return;
				const tops = [];
				const walker = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
				let node = walker.nextNode();
				while (node) {
					if ((node.textContent || "").trim()) {
						const range = document.createRange();
						range.selectNodeContents(node);
						for (const rect of range.getClientRects()) if (rect.width > 0 && rect.height > 0) tops.push(rect.top);
					}
					node = walker.nextNode();
				}
				tops.sort((a, b) => a - b);
				let lines = 0;
				let last = null;
				for (const top of tops) {
					if (last === null || top - last > size * 0.5) { lines += 1; last = top; }
				}
				if (lines > 2) push("tell-headline-lines", el, lines + " lines at " + size + "px", lines);
			});
		}

		// 图标方块：一个图标独占一个有底色的小方块。
		safe(() => {
			const cls = el.getAttribute && el.getAttribute("class") || "";
			if (cls.indexOf("icon-[") === -1) return;
			const box = el.parentElement;
			if (!box || box.children.length !== 1 || (box.textContent || "").trim()) return;
			const r = getRect(box);
			if (r.width > 64 || r.height > 64 || Math.abs(r.width - r.height) > 4 || r.width < 20) return;
			const boxBg = getStyle(box).backgroundColor;
			if (!boxBg || boxBg === "transparent" || boxBg === "rgba(0, 0, 0, 0)") return;
			tiles.push(box);
		});

		// 真实图片数：<img>、<video>，以及用 url() 铺的背景图，面积至少 64x64。整帧一个计数。
		safe(() => {
			const isMedia = (tag === "IMG" && el.naturalWidth > 0) || tag === "VIDEO";
			if (!isMedia && (bg === "" || bg === "none" || !/url\\(/.test(bg))) return;
			const r = getRect(el);
			if (r.width >= 64 && r.height >= 64) pictures += 1;
		});
	}

	safe(() => {
		if (families.size > 2) push("tell-font-count", root, Array.from(families.keys()).join(", "), families.size);
	});
	safe(() => {
		if (tiles.length >= 3) push("tell-icon-tile", tiles[0], tiles.length + " icons in tinted squares", tiles.length);
	});
	safe(() => {
		const innermost = fakes.filter((a) => !fakes.some((b) => b !== a && a.contains(b)));
		for (const el of innermost) {
			const r = getRect(el);
			push("tell-fake-media", el, Math.round(r.width) + "x" + Math.round(r.height) + " gradient holding an icon", innermost.length);
		}
	});
	safe(() => {
		push("tell-few-pictures", root, pictures + " real picture(s)", pictures);
	});

	if (window.__vetdProbeCache === shared) window.__vetdProbeCache = null;
	return out;
})()`,n=e=>e.text?` — "${e.text}"`:"",a=(e,t)=>e==="app"?` If this direction really needs it, propose the direction again with \`${t}\` in \`devices\` and the reason.`:"",p={"tell-gradient":{applies:()=>!0,message:(e,t)=>`Gradient fill (${e.detail}). A gradient nothing asked for reads as generated: use a flat colour or a tone step between surfaces; a neutral scrim over a photograph is always fine. House rules in the skill.${a(t,"gradient")}`},"tell-gradient-text":{applies:()=>!0,message:(e,t)=>`Gradient-filled text${n(e)}. Set text in one solid colour; the words carry the emphasis.${a(t,"gradient")}`},"tell-shadow":{applies:(e,t)=>t==="page"||(e.value??1)>.08,message:(e,t)=>`Shadow on an element at rest (${e.detail})${n(e)}. Separate surfaces with a tone step or space; shadows belong to what floats — a menu, a popover, a dialog.${t==="app"?` On app screens a resting card may carry at most a faint blur under 8% black.${a(t,"shadow")}`:""}`},"tell-glass":{applies:()=>!0,message:(e,t)=>`Backdrop blur (${e.detail}) — glass nothing asked for reads as generated. Use an opaque surface one tone step from the ground.${a(t,"glass")}`},"tell-micro-label":{applies:(e,t,l)=>t==="page"||l>1,message:(e,t)=>`Tiny tracked uppercase label (${e.detail})${n(e)}. Use sentence case at a readable size${t==="page"?", or put the information in the heading itself — no eyebrows":", 12-14px grey above the value"}.${a(t,"tracked-caps")}`},"tell-small-text":{applies:(e,t)=>(e.value??0)<(t==="page"?13:11),message:(e,t)=>`Text at ${e.detail}${n(e)}. ${t==="page"?"Nothing meant to be read goes below 13px on a page; running text is 16px or more.":"Nothing on an app screen goes below 11px; meta and axis text sit at 11-12px."}`},"tell-mono":{applies:(e,t)=>t==="page",message:e=>`Monospace outside code (${e.detail})${n(e)}. Use the text face, with tabular-nums where figures align; monospace belongs in <pre>/<code> only.`},"tell-font-count":{applies:()=>!0,message:(e,t)=>`${e.value} typefaces in use (${e.detail}). Two at most — the direction's display and text faces; often one is enough.${a(t,"third-face")}`},"tell-headline-lines":{applies:(e,t)=>t==="page",message:e=>`Headline renders on ${e.detail}${n(e)}. Headlines hold to two lines: cut words first, then widen the measure, change the size last.`},"tell-icon-tile":{applies:()=>!0,message:e=>`${e.detail}. Icon-topped cards and icons in tinted squares are generated-UI tells: put a plain 16px icon inline with its label, or drop it and let the words and numbers lead.`},"tell-fake-media":{applies:()=>!0,message:e=>`Picture slot faked with ${e.detail}${n(e)}. A poster, cover, thumbnail or backdrop is a real picture: vetd_assets search, then get it at this slot's size and use it with object-cover. Real film posters and brand art are not downloaded — make the item fictional with a real photograph under its title.`},"tell-few-pictures":{applies:(e,t)=>t==="page"&&(e.value??0)<4,message:e=>`The page carries ${e.detail}. A landing page needs at least four, usually six to twelve, of one family: find them with vetd_assets (queries from the subject's place, materials and objects) and place them large where the blueprints put pictures.`},"tell-emoji":{applies:()=>!0,message:e=>`Emoji "${e.detail}" in the design${n(e)}. Use words, or an Iconify glyph where a symbol helps.`}},w=Object.keys(p);function g(e){if(typeof e!="object"||e===null)return!1;const t=e;return typeof t.rule=="string"&&t.rule.startsWith("tell-")&&typeof t.detail=="string"&&typeof t.text=="string"&&(t.source===null||typeof t.source=="string")&&(t.value===null||typeof t.value=="number"||t.value===void 0)}function m(e,t){if(e===null)return{file:t,line:null};const l=e.lastIndexOf(":");if(l<0)return{file:e,line:null};const i=Number.parseInt(e.slice(l+1),10);return Number.isFinite(i)?{file:e.slice(0,l),line:i}:{file:e,line:null}}function y(e,t,l){if(!l||!Array.isArray(e))return[];const i=`frames/${t}.tsx`,u=e.filter(g).map(s=>({...s,value:s.value??null})),r=new Map;for(const s of u)r.set(s.rule,(r.get(s.rule)??0)+1);const d=[];for(const s of u){const c=p[s.rule];if(!c||l.allow.includes(s.rule)||!c.applies(s,l.mode,r.get(s.rule)??0))continue;const{file:o,line:h}=m(s.source,i),f=o.startsWith("components/")||o==="frames/_layout.tsx";o!==i&&!f||d.push({file:o,line:h,rule:s.rule,message:c.message(s,l.mode)})}return d}export{b as TELLS_PROBE_SCRIPT,w as TELL_RULE_IDS,y as tellIssues};
