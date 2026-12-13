import{aA as A,g as M,N as x,ap as I,aq as N,aB as g,ao as P,aC as F,aD as $}from"./index-DmjQcKqV.js";import{F as y,T as O,b as C,S as H,N as L,d as S,e as f,f as T,g as w,h as k,w as W,j as D,k as B,l as U,o as X}from"./offscreen-raster-aoy1zpy-.js";import{l as v,a as j}from"./pdf-uYRdNMvv.js";const u="data-vetd-scroller",R=`(function () {
	var vh = window.innerHeight;
	var root = document.scrollingElement || document.documentElement;
	var best = { el: null, kind: "document", hidden: Math.max(0, root.scrollHeight - vh), top: 0, bottom: vh };
	var all = document.querySelectorAll("*");
	for (var i = 0; i < all.length; i += 1) {
		var el = all[i];
		try {
			var overflow = getComputedStyle(el).overflowY;
			if (overflow !== "auto" && overflow !== "scroll" && overflow !== "overlay") continue;
			var rect = el.getBoundingClientRect();
			if (rect.width <= 0 || rect.height <= 0) continue;
			var top = Math.max(0, rect.top + el.clientTop);
			var bottom = Math.min(vh, rect.top + el.clientTop + el.clientHeight);
			if (bottom - top <= 0) continue;
			var hidden = el.scrollHeight - (bottom - top);
			if (hidden > 1 && hidden > best.hidden) best = { el: el, kind: "element", hidden: hidden, top: top, bottom: bottom };
		} catch (e) {}
	}
	return best;
})`,z=`(() => {
	var marked = document.querySelectorAll("[${u}]");
	for (var i = 0; i < marked.length; i += 1) marked[i].removeAttribute("${u}");
	var found = ${R}();
	if (found.el) found.el.setAttribute("${u}", "");
	return {
		viewportWidth: window.innerWidth,
		viewportHeight: window.innerHeight,
		kind: found.kind,
		hidden: Math.round(found.hidden),
		top: Math.round(found.top),
		bottom: Math.round(found.bottom)
	};
})()`;function h(t){return typeof t=="number"&&Number.isFinite(t)?t:null}function G(t){if(typeof t!="object"||t===null)return null;const e=t,o=h(e.viewportWidth),n=h(e.viewportHeight),i=h(e.hidden),a=h(e.top),l=h(e.bottom),r=e.kind==="document"||e.kind==="element"?e.kind:null;return o===null||n===null||i===null||a===null||l===null||!r||n<=0||l<=a?null:{viewportWidth:o,viewportHeight:n,kind:r,hidden:Math.max(0,i),top:a,bottom:l}}function K(t,e){const o=JSON.stringify(t),n=Math.max(0,Math.round(e));return`(() => {
	var ID = ${o};
	var TOP = ${n};
	window.__vetdScrollAt = null;
	${O}
	var apply = function () {
		var el = document.querySelector("[${u}]");
		if (!el) {
			var found = ${R}();
			el = found.el;
			if (el) el.setAttribute("${u}", "");
		}
		var target = el || document.scrollingElement || document.documentElement;
		document.documentElement.style.scrollBehavior = "auto";
		target.style.scrollBehavior = "auto";
		target.scrollTop = TOP;
		window.__vetdScrollAt = TOP;
	};
	${C(`if (${H} && typeof window.__vetdPainted === "string") {
		window.__vetdNavFrom = "";
		apply();
		return;
	}
	${L}
	var SCROLL_DEADLINE = Date.now() + 60000;
	(function waitPaint() {
		if (window.__vetdPrepareToken !== TOKEN) return;
		if (!${y}) {
			if (Date.now() < SCROLL_DEADLINE) requestAnimationFrame(waitPaint);
			return;
		}
		apply();
	})();`)}
})()`}function V(t){return`${y} && window.__vetdScrollAt === ${Math.max(0,Math.round(t))}`}const Y=`(() => {
	var el = document.querySelector("[${u}]");
	if (el) { el.scrollTop = 0; el.removeAttribute("${u}"); }
	var root = document.scrollingElement || document.documentElement;
	root.scrollTop = 0;
	window.__vetdScrollAt = null;
	return true;
})()`,E=3,J=50,Z=6e4,Q=1;function q(t){return(t instanceof Error?t.message:String(t)).includes("Capture timed out")}function tt(t){return`design-raster:${t}:delivery`}async function b(t,e,o,n){for(let i=0;;i+=1)try{return await et(t,e,o,n)}catch(a){if(i>=Q||!q(a))throw a}}async function et(t,e,o,n){return t.capture(W({url:U(e.port),width:e.width,height:o,sessionKey:tt(e.port),prepareScript:B(e.frameId),readyExpression:D,settleMs:J,timeoutMs:Z,format:e.format,...e.format==="jpeg"?{quality:e.quality??.92}:{},...e.pixelRatio===void 0?{}:{pixelRatio:e.pixelRatio},...n}))}async function nt(t,e,o,n){const i=A(e);if(i)return{dataUrl:e,cssWidth:o,cssHeight:n,pixelWidth:i.width,pixelHeight:i.height};const a=await t.loadImage(e);return{dataUrl:e,cssWidth:o,cssHeight:n,pixelWidth:a.naturalWidth,pixelHeight:a.naturalHeight}}async function _(t,e,o){let n=Math.min(Math.max(1,Math.round(e.height)),f),i=w(e.width,e.height,e.pixelRatio);for(let a=0;;a+=1){const l=await b(t,e,n,{...T(i),probeScript:z}),r=G(l.probe);if(!r)return{shot:l,viewportHeight:n,rest:null,ratio:i};const c=n+r.hidden,d=o?w(e.width,c,e.pixelRatio):i,s=r.hidden>0&&n<f&&a<E,p=!s&&i!==d&&a<E;if(s||p){n=Math.min(c,f),i=d;continue}return r.hidden===0?{shot:l,viewportHeight:n,rest:null,ratio:i}:{shot:l,viewportHeight:n,rest:{hidden:r.hidden,top:r.top,bottom:r.bottom},ratio:i}}}async function ot(t,e){const{shot:o,viewportHeight:n,rest:i,ratio:a}=await _(t,e,!0);return i===null?nt(t,o.dataUrl,e.width,n):it(t,e,o,i,n,a)}async function gt(t,e){const{viewportHeight:o,rest:n}=await _(t,e,!1);return n===null?o:S({viewportHeight:o,...n}).height}async function it(t,e,o,n,i,a){const l=S({viewportHeight:i,...n}),r=k({width:e.width,height:l.height,format:e.format,quality:e.quality??.94});try{for(const[d,s]of l.tiles.entries()){const p=d===l.tiles.length-1,m=d===0?o:await b(t,e,i,{...T(a),prepareScript:K(e.frameId,s.scrollTop),readyExpression:V(s.scrollTop),...p?{probeScript:Y}:{}});r.add({dataUrl:m.dataUrl,scaleFactor:m.scaleFactor,srcTop:s.srcTop,rows:s.srcBottom-s.srcTop,destTop:s.destTop})}}catch(d){throw r.cancel(),d}return{...await r.finish(),cssWidth:e.width,cssHeight:l.height}}function rt({frame:t,frameError:e}){const o=(e??x)(t.id);if(o)throw new Error(`Frame "${t.id}" cannot build:
${o}`)}async function wt(t,e){const{frame:o}=t;if(rt(t),X()){const a=M().capture;if(!a)throw new Error("offscreen capture unavailable");return ot({capture:l=>a.offscreen(l),loadImage:v},{port:t.port,frameId:o.id,width:o.width,height:o.height,format:e,...t.pixelRatio===void 0?{}:{pixelRatio:t.pixelRatio}})}const n=await t.captureInCanvas(o.id),i=await v(n);return{dataUrl:n,cssWidth:o.width,cssHeight:o.height,pixelWidth:i.naturalWidth,pixelHeight:i.naturalHeight}}const at='\\/:*?"<>|';function lt(t){return new Promise((e,o)=>{$(t,(n,i)=>{n?o(n):e(i)})})}function st(t){return t.base64!==void 0?t.base64:t.bytes?P(t.bytes):""}function ct(t){return t.bytes!==void 0?t.bytes:t.base64?F(t.base64):new Uint8Array}function dt(t,e,o){let n="",i=!1;for(const r of e.title){const c=r.charCodeAt(0)<32||at.includes(r);c&&!i?n+="-":c||(n+=r),i=c}const a=n.replace(/\s+/g," ").trim().replace(/^[-. ]+|[-. ]+$/g,""),l=a.length>0?a:e.id;return`${String(t+1).padStart(2,"0")}-${l}.${o}`}async function ut(t){const{frames:e,kind:o}=t;if(e.length===0)return null;const n=e.length,i=o==="pdf"?"jpeg":"png",a=[];for(const l of e)a.push(await t.capture(l,i)),t.onProgress?.(a.length,n);if(o==="pdf"){const l=a.map(r=>({jpeg:I(r.dataUrl),width:r.pixelWidth,height:r.pixelHeight,pageWidth:r.cssWidth}));return{kind:"pdf",fileName:`${t.designName}-frames.pdf`,bytes:j(l,Math.max(...l.map(r=>r.pageWidth??0))),frameIds:e.map(r=>r.id)}}return{kind:"images",files:e.map((l,r)=>({frameId:l.id,fileName:dt(r,l,"png"),base64:N(a[r]?.dataUrl??"")}))}}async function ht(t,e,o,n){if(t.kind==="pdf")return o(t.fileName,await g(t.bytes),{title:n,filters:[{name:"PDF",extensions:["pdf"]}]});const[i]=t.files;if(t.files.length===1&&i)return o(i.fileName,st(i),{title:n,filters:[{name:"PNG",extensions:["png"]}]});const a={};for(const r of t.files)a[r.fileName]=[ct(r),{level:0}];const l=await lt(a);return o(`${e}-frames.zip`,await g(l),{title:n,filters:[{name:"ZIP",extensions:["zip"]}]})}async function vt(t){const e=await ut(t);return e?ht(e,t.designName,t.saveAs,t.saveTitle):null}export{rt as a,st as b,wt as c,vt as e,gt as m,ut as r};
