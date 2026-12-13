function R(o,r){return o.x===r.x?o.y-r.y:o.x-r.x}function x(o){return new Promise((r,i)=>{const s=new Image;s.onload=()=>r(s),s.onerror=()=>i(new Error("failed to decode captured image")),s.src=o})}function P(o,r){const i=new TextEncoder,s=[],f=[];let a=0;const e=t=>{const n=typeof t=="string"?i.encode(t):t;s.push(n),a+=n.length},d=t=>{f[t]=a,e(`${t} 0 obj
`)},c=(t,n)=>3+t*3+n,h=2+o.length*3;e(`%PDF-1.4
%âãÏÓ
`),d(1),e(`<< /Type /Catalog /Pages 2 0 R >>
endobj
`),d(2);const j=o.map((t,n)=>`${c(n,2)} 0 R`).join(" ");e(`<< /Type /Pages /Count ${o.length} /Kids [${j}] >>
endobj
`),o.forEach((t,n)=>{const l=t.pageWidth??r,w=t.width>0?l*t.height/t.width:l,m=l.toFixed(2),u=w.toFixed(2);d(c(n,0)),e(`<< /Type /XObject /Subtype /Image /Width ${t.width} /Height ${t.height} /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /DCTDecode /Length ${t.jpeg.length} >>
stream
`),e(t.jpeg),e(`
endstream
endobj
`);const b=i.encode(`q ${m} 0 0 ${u} 0 0 cm /Im0 Do Q
`);d(c(n,1)),e(`<< /Length ${b.length} >>
stream
`),e(b),e(`endstream
endobj
`),d(c(n,2)),e(`<< /Type /Page /Parent 2 0 R /MediaBox [0 0 ${m} ${u}] /Resources << /XObject << /Im0 ${c(n,0)} 0 R >> >> /Contents ${c(n,1)} 0 R >>
endobj
`)});const y=a;e(`xref
0 ${h+1}
0000000000 65535 f 
`);for(let t=1;t<=h;t+=1)e(`${String(f[t]??0).padStart(10,"0")} 00000 n 
`);e(`trailer
<< /Size ${h+1} /Root 1 0 R >>
startxref
${y}
%%EOF
`);const g=new Uint8Array(a);let $=0;for(const t of s)g.set(t,$),$+=t.length;return g}export{P as a,R as b,x as l};
