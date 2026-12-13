import{g as T,ao as J}from"./index-CvMSf5fJ.js";import{LAYOUT_PROBE_SCRIPT as X}from"./layout-probe-tzAIW5MX.js";import{TELLS_PROBE_SCRIPT as H}from"./tells-probe-J75gA72g.js";const K="vetd-offscreen",W="vetd-storage";function pt(t){if(t===null||typeof t!="object"||Array.isArray(t))return null;const e={};for(const[n,r]of Object.entries(t)){if(typeof r!="string")return null;e[n]=r}return e}function Y(t){const e=Math.round(t.viewportHeight),n=Math.round(t.top),r=Math.max(1,Math.round(t.bottom)-n),o=Math.max(0,Math.round(t.hidden)),i=r+o,d=e+o;if(o===0)return{height:d,tiles:[{scrollTop:0,srcTop:0,srcBottom:e,destTop:0}]};const a=[];a.push({scrollTop:0,srcTop:0,srcBottom:n+r,destTop:0});let s=r;for(;s<i;){const f=Math.min(s,i-r),l=s-f,u=Math.min(r-l,i-s);a.push({scrollTop:f,srcTop:n+l,srcBottom:n+l+u,destTop:n+s}),s+=u}const c=a[a.length-1];return c&&(c.srcBottom=e),{height:d,tiles:a}}const E=16384;function G(t,e,n){const r=n??(typeof window>"u"?1:window.devicePixelRatio||1),o=Math.min(r,E/Math.max(1,e),E/Math.max(1,t));return r>1&&o<=1?1:null}function z(t){return t===null?{}:{pixelRatio:t,exactPixelRatio:!0}}function x(t,e){let n=null,r=null,o=1;return{async add(i){const d=await(await fetch(i.dataUrl)).blob(),a=i.scaleFactor>0?i.scaleFactor:1;if(n===null||r===null){if(o=Math.min(a,e.maxEdge/t.height,e.maxEdge/t.width),n=new OffscreenCanvas(Math.max(1,Math.round(t.width*o)),Math.max(1,Math.round(t.height*o))),r=n.getContext("2d"),!r)throw new Error("2D context unavailable");r.fillStyle=e.background,r.fillRect(0,0,n.width,n.height)}const s=Math.round(i.srcTop*a),c=Math.round((i.srcTop+i.rows)*a)-s,f=Math.round(t.width*a),l=Math.round(i.destTop*o),u=Math.round((i.destTop+i.rows)*o)-l,w=n.width;if(c<=0||f<=0||u<=0)return;const h=await createImageBitmap(d,0,s,f,c,f===w&&c===u?{}:{resizeWidth:w,resizeHeight:u,resizeQuality:"high"});try{r.drawImage(h,0,l)}finally{h.close()}},async finish(){if(n===null)throw new Error("tall frame produced no tiles");const i=await n.convertToBlob(t.format==="png"?{type:"image/png"}:{type:"image/jpeg",quality:t.quality});return{dataUrl:await new Promise((a,s)=>{const c=new FileReader;c.onload=()=>typeof c.result=="string"?a(c.result):s(new Error("stitch encode failed")),c.onerror=()=>s(new Error("stitch encode failed")),c.readAsDataURL(i)}),pixelWidth:n.width,pixelHeight:n.height}}}}const A={maxEdge:E,background:"#ffffff"};function V(t){return`const createStitchJob = ${x.toString()};
const job = createStitchJob(${JSON.stringify(t)}, ${JSON.stringify(A)});
let chain = Promise.resolve();
self.onmessage = (event) => {
	const message = event.data;
	if (message.type === "piece") {
		chain = chain.then(() => job.add(message.piece));
		chain.catch(() => {});
		return;
	}
	chain
		.then(() => job.finish())
		.then(
			(image) => self.postMessage({ image }),
			(error) => self.postMessage({ error: String((error && error.message) || error) }),
		);
};`}function Q(t){if(typeof Worker>"u"||typeof OffscreenCanvas>"u")return null;const e=URL.createObjectURL(new Blob([V(t)],{type:"text/javascript"}));try{return new Worker(e)}catch{return null}finally{URL.revokeObjectURL(e)}}function Z(t){const e=Q(t);if(!e)return q(t);const n=new Promise((o,i)=>{e.onmessage=d=>{e.terminate();const a=d.data;"image"in a?o(a.image):i(new Error(a.error))},e.onerror=()=>{e.terminate(),i(new Error("stitch worker crashed"))}});n.catch(()=>{});const r=o=>e.postMessage(o);return{add:o=>r({type:"piece",piece:o}),finish:()=>(r({type:"finish"}),n),cancel:()=>e.terminate()}}function q(t){const e=x(t,A);let n=Promise.resolve();return{add:r=>{n=n.then(()=>e.add(r)),n.catch(()=>{})},finish:()=>n.then(()=>e.finish()),cancel:()=>{}}}const tt=`[...(${X}), ...(${H})]`,P=3,g=4096;function et(){try{return typeof T().capture?.offscreen=="function"}catch{return!1}}const nt=256*1024,p=new Map;function rt(t,e){const n=JSON.stringify(e),r=n.length>nt?null:n;r===null&&p.get(t)!==null&&console.warn(`[vetd] localStorage 快照过大（${n.length} 字符），离屏截图不再同步画布状态`);const o=!p.has(t)||p.get(t)!==r;return p.set(t,r),o}function S(t){const e=`http://127.0.0.1:${t}/?${K}=1`,n=p.get(t);return n?`${e}&${W}=${encodeURIComponent(n)}`:e}function m(t,e){return e===null?`design-raster:${t}:delivery`:`design-raster:${t}:${e}`}const b=`(function () {
	var segment = location.pathname.replace(/^\\/+|\\/+$/g, "");
	try { segment = decodeURIComponent(segment); } catch (error) {}
	return segment === "" ? ${JSON.stringify(J)} : segment;
})()`,F='(history.state && history.state.key ? history.state.key : "initial")',v=`(function () {
	var painted = window.__vetdPainted;
	if (typeof painted !== "string") return false;
	if (window.__vetdNavFrom === null) return false;
	if (window.__vetdNavFrom && ${F} === window.__vetdNavFrom) return false;
	return painted === ${b};
})()`,R=`${v} && Array.from(document.querySelectorAll("img")).every((img) => img.complete)`,D=`window.__vetdPainted = null;
	window.__vetdNavFrom = ${F};
	window.postMessage({ vetd: true, type: "show-frame", id: ID }, "*");`,O=`${b} === ID`,ot=3e3;function L(t){return`var TOKEN = {};
	window.__vetdPrepareToken = TOKEN;
	window.__vetdNavFrom = null;
	var BOOT_DEADLINE = Date.now() + ${ot};
	(function run() {
		if (window.__vetdPrepareToken !== TOKEN) return;
		if (window.__vetdBooted !== true && Date.now() < BOOT_DEADLINE) {
			setTimeout(run, 20);
			return;
		}
		${t}
	})();`}function C(t,e){return`(function () {
	if (window.__vetdPrepareToken === undefined) {
		${t};
		return false;
	}
	return (${e});
})()`}function M(t){const{prepareScript:e,readyExpression:n}=t;return!e||!n?t:{...t,readyExpression:C(e,n)}}function k(t){return`(() => {
	${$}
	${U(t)};
})()`}function U(t){return`(() => {
	var ID = ${JSON.stringify(t)};
	${L(`if (${O}) {
		window.__vetdPainted = null;
		window.__vetdNavFrom = "";
		requestAnimationFrame(function () {
			document.fonts.ready.then(function () {
				requestAnimationFrame(function () {
					if (window.__vetdPainted === null) window.__vetdPainted = ID;
				});
			});
		});
		return;
	}
	${D}`)}
})()`}function it(t){const e=t instanceof Error?t.message:String(t);return e.includes("ERR_CONNECTION_REFUSED")||e.includes("ECONNREFUSED")}function B(){const t=T().capture;if(!t)throw new Error("offscreen capture unavailable");return{capture:e=>t.offscreen(e)}}async function at(t,e=B()){const n=Math.min(t.height,g),r=i=>e.capture(M({url:S(t.port),width:t.width,height:n,sessionKey:m(t.port,t.slot??null),prepareScript:k(t.frameId),readyExpression:R,settleMs:50,timeoutMs:2e4,format:t.format??"jpeg",quality:t.quality,...t.pixelRatio===void 0?{}:{pixelRatio:t.pixelRatio},...i})),o=t.probeLayout===!0?{probeScript:tt}:{};if(t.height<=g){const i=await r(o);return{dataUrl:i.dataUrl,probe:i.probe}}return st(t,n,r,o)}async function st(t,e,n,r){const o=Y({viewportHeight:e,top:0,bottom:e,hidden:t.height-e}),i={width:t.width,height:t.height},d=z(G(t.width,o.height,t.pixelRatio)),a=Z({width:t.width,height:o.height,format:t.format??"jpeg",quality:t.quality});let s;try{for(const[f,l]of o.tiles.entries()){const u=f===0,w=f===o.tiles.length-1,h={x:0,y:l.scrollTop,width:t.width,height:e},_=await n({...d,prepareScript:N(t.frameId,i,h,!u),readyExpression:I(h),...u?r:{},...w?{probeScript:ct}:{}});u&&(s=_.probe),a.add({dataUrl:_.dataUrl,scaleFactor:_.scaleFactor,srcTop:l.srcTop,rows:l.srcBottom-l.srcTop,destTop:l.destTop})}}catch(f){throw a.cancel(),f}const{dataUrl:c}=await a.finish();return{dataUrl:c,probe:s}}const y="vetd-raster-tile",$=`var tileStyle = document.getElementById("${y}");
	if (tileStyle) tileStyle.remove();
	window.__vetdTileAt = null;`;function N(t,e,n,r=!1){const o=Math.round(n.x),i=Math.round(n.y),d=`html{width:${Math.round(e.width)}px !important;height:${Math.round(e.height)}px !important;min-width:0 !important;min-height:0 !important;transform:translate(${-o}px,${-i}px) !important}*{scrollbar-width:none !important}`;return`(() => {
	var AT = ${JSON.stringify(j(n))};
	window.__vetdTileAt = null;
	// 先定尺寸再切帧：目标帧一次就按最终尺寸排版、画完。反过来的话超宽/超高的重页面要
	// 整页排两遍，负载高时会拖过截图时限。
	var style = document.getElementById("${y}");
	if (!style) {
		style = document.createElement("style");
		style.id = "${y}";
		document.head.appendChild(style);
	}
	style.textContent = ${JSON.stringify(d)};
	var ID = ${JSON.stringify(t)};
	if (${r} && ${O} && window.__vetdPainted === ID) {
		window.__vetdPrepareToken = {};
		window.__vetdNavFrom = "";
	} else {
		${U(t)};
	}
	var TILE_TOKEN = window.__vetdPrepareToken;
	var TILE_DEADLINE = Date.now() + 20000;
	(function waitPaint() {
		if (window.__vetdPrepareToken !== TILE_TOKEN) return;
		if (!${v}) {
			if (Date.now() < TILE_DEADLINE) requestAnimationFrame(waitPaint);
			return;
		}
		// 页面自己滚过（锚点、聚焦）的话平移就对不上了：滚动恒在原点。
		if (window.scrollX !== 0 || window.scrollY !== 0) window.scrollTo(0, 0);
		requestAnimationFrame(function () {
			if (window.__vetdPrepareToken === TILE_TOKEN) window.__vetdTileAt = AT;
		});
	})();
})()`}const ct=`(() => {
	${$}
	return true;
})()`;function j(t){return`${Math.round(t.x)},${Math.round(t.y)}`}function I(t){return`${R} && window.__vetdTileAt === ${JSON.stringify(j(t))}`}function lt(t,e=B().capture){return e(M({url:S(t.port),width:Math.round(t.rect.width),height:Math.round(t.rect.height),sessionKey:m(t.port,t.slot),prepareScript:N(t.frameId,t.frame,t.rect),readyExpression:I(t.rect),settleMs:50,timeoutMs:2e4,format:"jpeg",quality:t.quality,pixelRatio:t.pixelRatio,exactPixelRatio:!0}))}function dt(t){try{const e=T().capture;if(!e)return;for(let n=0;n<P;n+=1)e.releaseOffscreen(m(t,n));e.releaseOffscreen(m(t,null))}catch{}}const wt=Object.freeze(Object.defineProperty({__proto__:null,FRAME_PAINTED_EXPRESSION:v,FRAME_READY_EXPRESSION:R,NAVIGATE_TO_FRAME_STATEMENTS:D,OFFSCREEN_MAX_VIEWPORT_PX:g,OFFSCREEN_RASTER_SLOTS:P,SHOWING_FRAME_EXPRESSION:O,TILE_CLEAR_STATEMENTS:$,afterEngineBoot:L,captureFrameOffscreen:at,captureTileOffscreen:lt,framePrepareScript:k,isOffscreenServerUnavailable:it,offscreenEngineUrl:S,offscreenRasterSupported:et,rearmOnReload:C,releaseOffscreenRasterSession:dt,setOffscreenStorageSeed:rt,tilePrepareScript:N,tileReadyExpression:I,withReloadRearm:M},Symbol.toStringTag,{value:"Module"}));export{v as F,D as N,P as O,O as S,$ as T,lt as a,L as b,at as c,Y as d,g as e,z as f,G as g,Z as h,it as i,R as j,k,S as l,wt as m,et as o,pt as p,dt as r,rt as s,M as w};
