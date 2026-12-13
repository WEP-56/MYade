import{ab as U,H as _,e as P,ac as L,T as q,ad as B,D as V}from"./index-Cwo6cuJx.js";const O=2048,D=.82,F="#f8fafc";function J(o,e=O){if(o.length===0)return null;let c=Number.POSITIVE_INFINITY,a=Number.POSITIVE_INFINITY,l=Number.NEGATIVE_INFINITY,r=Number.NEGATIVE_INFINITY;for(const t of o)c=Math.min(c,t.x),a=Math.min(a,t.y),l=Math.max(l,t.x+t.width),r=Math.max(r,t.y+t.height);const i=l-c,s=r-a;if(!(i>0)||!(s>0))return null;const u=Math.min(1,e/Math.max(i,s));return{bounds:{x:c,y:a,width:i,height:s},scale:u,width:Math.max(1,Math.round(i*u)),height:Math.max(1,Math.round(s*u))}}async function $(o,e,c,a){const l=i=>new Promise(s=>{i.onsuccess=()=>s(i.result),i.onerror=()=>s(null)}),r=await new Promise(i=>{try{const s=indexedDB.open(e.dbName);s.onupgradeneeded=()=>s.transaction?.abort(),s.onsuccess=()=>{const u=s.result;u.onversionchange=()=>u.close(),i(u)},s.onerror=()=>i(null)}catch{i(null)}});if(!r)return null;try{if(!r.objectStoreNames.contains(e.rasterStore)||!r.objectStoreNames.contains(e.tileStore))return null;const i=r.transaction(e.rasterStore,"readonly").objectStore(e.rasterStore),s=await Promise.all(o.frames.map(n=>l(i.get(n.key)))),u=[];o.frames.forEach((n,d)=>{const h=s[d];h&&h.v===2&&typeof h.tiles=="number"&&u.push({frame:n,tiles:h.tiles})});const t=c(u.map(n=>n.frame),e.maxEdge);if(!t||a())return null;const A=t.scale<=e.thumbRatio?[e.thumbRatio,e.halfRatio]:[e.halfRatio],R=new OffscreenCanvas(t.width,t.height),g=R.getContext("2d");if(!g)return null;g.fillStyle=e.background,g.fillRect(0,0,t.width,t.height);let M=0;for(const n of u){let d=!1;for(let h=0;h<n.tiles;h+=1){if(a())return null;let f=null;for(const k of A){const p=await l(r.transaction(e.tileStore,"readonly").objectStore(e.tileStore).get(`${n.frame.key}::${k}::${h}`));if(p&&typeof p=="object"&&p.blob instanceof Blob){f=p;break}}if(!f||!f.rect||!(f.blob instanceof Blob))continue;const N=n.frame.width/(f.frameWidth||n.frame.width),E=n.frame.height/(f.frameHeight||n.frame.height),v=Math.max(1,Math.round(f.rect.width*N*t.scale)),T=Math.max(1,Math.round(f.rect.height*E*t.scale));let x;try{x=await createImageBitmap(f.blob,{resizeWidth:v,resizeHeight:T,resizeQuality:"medium"})}catch{continue}try{g.drawImage(x,(n.frame.x+f.rect.x*N-t.bounds.x)*t.scale,(n.frame.y+f.rect.y*E-t.bounds.y)*t.scale,v,T),d=!0}finally{x.close()}}d&&(M+=1)}if(M===0||a())return null;const C=await R.convertToBlob({type:"image/jpeg",quality:e.quality}),w=await new Promise(n=>{const d=new FileReader;d.onload=()=>n(typeof d.result=="string"?d.result:null),d.onerror=()=>n(null),d.readAsDataURL(C)});if(w===null||a())return null;if(o.saveAs===null)return w;if(!r.objectStoreNames.contains(e.coverStore))return null;const y=r.transaction(e.coverStore,"readwrite");return y.objectStore(e.coverStore).put(w,o.saveAs),await new Promise(n=>{y.oncomplete=()=>n(),y.onerror=()=>n(),y.onabort=()=>n()}),null}catch{return null}finally{r.close()}}let m,H=0;const b=new Map;function W(){if(m!==void 0||(m=null,typeof Worker>"u"||typeof OffscreenCanvas>"u"))return m;const o={dbName:V,rasterStore:B,tileStore:q,coverStore:L,thumbRatio:P,halfRatio:_,maxEdge:O,quality:D,background:F},e=`const planCover = ${J.toString()};
const composeCoverJob = ${$.toString()};
const env = ${JSON.stringify(o)};
const queue = [];
let running = null;
let busy = false;
const drain = async () => {
	if (busy) return;
	busy = true;
	while (queue.length > 0) {
		const job = queue.shift();
		const state = { id: job.id, cancelled: false };
		running = state;
		const dataUrl = await composeCoverJob(job, env, planCover, () => state.cancelled).catch(() => null);
		running = null;
		if (!state.cancelled) self.postMessage({ id: job.id, dataUrl });
	}
	busy = false;
};
self.onmessage = (event) => {
	const message = event.data;
	if (message.type === "cancel") {
		const index = queue.findIndex((job) => job.id === message.id);
		if (index >= 0) queue.splice(index, 1);
		else if (running && running.id === message.id) running.cancelled = true;
		return;
	}
	queue.push(message);
	void drain();
};`,c=URL.createObjectURL(new Blob([e],{type:"text/javascript"}));try{const a=new Worker(c);a.onmessage=l=>{const r=b.get(l.data.id);b.delete(l.data.id),r?.(l.data.dataUrl)},a.onerror=()=>{m=null,a.terminate();for(const l of b.values())l(null);b.clear()},m=a}catch{m=null}finally{URL.revokeObjectURL(c)}return m}function j(o,e,c,a){if(e.length===0||a?.aborted)return Promise.resolve(null);const l=W();if(!l)return Promise.resolve(null);const r=H++;return new Promise(i=>{const s=()=>{b.delete(r);const t={type:"cancel",id:r};l.postMessage(t),i(null)};b.set(r,t=>{a?.removeEventListener("abort",s),i(t)}),a?.addEventListener("abort",s,{once:!0});const u={type:"compose",id:r,frames:e.map(t=>({key:U(o,t.id),x:t.x,y:t.y,width:t.width,height:t.height})),saveAs:c?o:null};l.postMessage(u)})}function z(o,e,c){return j(o,e,!1,c)}const S=new Map;let I=!1;async function Y(){I=!0;try{for(;;){const o=S.entries().next();if(o.done)return;const[e,c]=o.value;S.delete(e),await j(e,c,!0)}}finally{I=!1}}function Q(o,e){S.set(o,e),I||Y()}export{z as composeCover,J as planCover,Q as refreshCover};
