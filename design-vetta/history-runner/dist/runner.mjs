import { createHash as Nr } from "node:crypto";
import v from "node:fs";
import { join as M, dirname as sr } from "node:path";
import { inflateSync as ge, deflateSync as ye } from "node:zlib";
var O = Uint8Array, G = Uint16Array, Ir = Int32Array, Mr = new O([
  0,
  0,
  0,
  0,
  0,
  0,
  0,
  0,
  1,
  1,
  1,
  1,
  2,
  2,
  2,
  2,
  3,
  3,
  3,
  3,
  4,
  4,
  4,
  4,
  5,
  5,
  5,
  5,
  0,
  /* unused */
  0,
  0,
  /* impossible */
  0
]), kr = new O([
  0,
  0,
  0,
  0,
  1,
  1,
  2,
  2,
  3,
  3,
  4,
  4,
  5,
  5,
  6,
  6,
  7,
  7,
  8,
  8,
  9,
  9,
  10,
  10,
  11,
  11,
  12,
  12,
  13,
  13,
  /* unused */
  0,
  0
]), Cr = new O([16, 17, 18, 0, 8, 7, 9, 6, 10, 5, 11, 4, 12, 3, 13, 2, 14, 1, 15]), _r = function(r, e) {
  for (var t = new G(31), n = 0; n < 31; ++n)
    t[n] = e += 1 << r[n - 1];
  for (var i = new Ir(t[30]), n = 1; n < 30; ++n)
    for (var a = t[n]; a < t[n + 1]; ++a)
      i[a] = a - t[n] << 5 | n;
  return { b: t, r: i };
}, br = _r(Mr, 2), qr = br.b, Or = br.r;
qr[28] = 258, Or[258] = 28;
var re = _r(kr, 0), we = re.b, Ur = re.r, Br = new G(32768);
for (var k = 0; k < 32768; ++k) {
  var er = (k & 43690) >> 1 | (k & 21845) << 1;
  er = (er & 52428) >> 2 | (er & 13107) << 2, er = (er & 61680) >> 4 | (er & 3855) << 4, Br[k] = ((er & 65280) >> 8 | (er & 255) << 8) >> 1;
}
var Z = (function(r, e, t) {
  for (var n = r.length, i = 0, a = new G(e); i < n; ++i)
    r[i] && ++a[r[i] - 1];
  var o = new G(e);
  for (i = 1; i < e; ++i)
    o[i] = o[i - 1] + a[i - 1] << 1;
  var l;
  if (t) {
    l = new G(1 << e);
    var s = 15 - e;
    for (i = 0; i < n; ++i)
      if (r[i])
        for (var h = i << 4 | r[i], c = e - r[i], f = o[r[i] - 1]++ << c, u = f | (1 << c) - 1; f <= u; ++f)
          l[Br[f] >> s] = h;
  } else
    for (l = new G(n), i = 0; i < n; ++i)
      r[i] && (l[i] = Br[o[r[i] - 1]++] >> 15 - r[i]);
  return l;
}), nr = new O(288);
for (var k = 0; k < 144; ++k)
  nr[k] = 8;
for (var k = 144; k < 256; ++k)
  nr[k] = 9;
for (var k = 256; k < 280; ++k)
  nr[k] = 7;
for (var k = 280; k < 288; ++k)
  nr[k] = 8;
var gr = new O(32);
for (var k = 0; k < 32; ++k)
  gr[k] = 5;
var Se = /* @__PURE__ */ Z(nr, 9, 0), pe = /* @__PURE__ */ Z(nr, 9, 1), de = /* @__PURE__ */ Z(gr, 5, 0), Me = /* @__PURE__ */ Z(gr, 5, 1), $r = function(r) {
  for (var e = r[0], t = 1; t < r.length; ++t)
    r[t] > e && (e = r[t]);
  return e;
}, K = function(r, e, t) {
  var n = e / 8 | 0;
  return (r[n] | r[n + 1] << 8) >> (e & 7) & t;
}, Fr = function(r, e) {
  var t = e / 8 | 0;
  return (r[t] | r[t + 1] << 8 | r[t + 2] << 16) >> (e & 7);
}, Pr = function(r) {
  return (r + 7) / 8 | 0;
}, yr = function(r, e, t) {
  return (e == null || e < 0) && (e = 0), (t == null || t > r.length) && (t = r.length), new O(r.subarray(e, t));
}, ke = [
  "unexpected EOF",
  "invalid block type",
  "invalid length/literal",
  "invalid distance",
  "stream finished",
  "no stream handler",
  ,
  // determined by compression function
  "no callback",
  "invalid UTF-8 data",
  "invalid extra field",
  "date not in range 1980-2099",
  "filename too long",
  "stream finishing",
  "invalid zip data",
  // determined by unknown compression method
  "comment too long"
], T = function(r, e, t) {
  var n = new Error(e || ke[r]);
  if (n.code = r, Error.captureStackTrace && Error.captureStackTrace(n, T), !t)
    throw n;
  return n;
}, Ee = function(r, e, t, n) {
  var i = r.length, a = n ? n.length : 0, o = i * 8, l = !t, s = e.i, h = l || s != 2, c = e.f || 0, f = e.p || 0, u = e.b || 0, m = e.l, g = e.d, w = e.m, p = e.n;
  if (!i || c && !m)
    return l ? new O(0) : t.subarray(0, e.b || 0);
  l && (t = new O(i * 3));
  var d = function(lr) {
    var ur = t.length;
    if (lr > ur) {
      var dr = new O(Math.max(ur * 2, lr));
      dr.set(t), t = dr;
    }
  };
  do {
    if (!m) {
      c = K(r, f, 1);
      var B = K(r, f + 1, 3);
      if (f += 3, B)
        if (B == 1)
          m = pe, g = Me, w = 9, p = 5;
        else if (B == 2) {
          var W = K(r, f, 31) + 257, $ = K(r, f + 10, 15) + 4, S = W + K(r, f + 5, 31) + 1;
          f += 14;
          for (var P = new O(S), y = new O(19), F = 0; F < $; ++F)
            y[Cr[F]] = K(r, f + F * 3, 7);
          f += $ * 3;
          for (var H = $r(y), rr = (1 << H) - 1, R = Z(y, H, 1), F = 0; F < S; ) {
            var N = R[K(r, f, rr)];
            f += N & 15;
            var E = N >> 4;
            if (E < 16)
              P[F++] = E;
            else {
              var z = 0, A = 0;
              for (E == 16 ? (A = 3 + K(r, f, 3), f += 2, z = P[F - 1]) : E == 17 ? (A = 3 + K(r, f, 7), f += 3) : E == 18 && (A = 11 + K(r, f, 127), f += 7); A--; )
                P[F++] = z;
            }
          }
          var I = P.subarray(0, W), j = P.subarray(W);
          w = $r(I), p = $r(j), m = Z(I, w, 1), g = Z(j, p, 1);
        } else
          T(1);
      else {
        var E = Pr(f) + 4, L = r[E - 4] | r[E - 3] << 8, x = E + L;
        if (x > i) {
          T(0);
          break;
        }
        h && d(u + L), t.set(r.subarray(E, Math.min(x, E + t.length - u)), u), e.b = u += L, e.p = f = x * 8, e.f = c;
        continue;
      }
      if (f > o) {
        T(0);
        break;
      }
    }
    h && d(u + 131072);
    for (var cr = (1 << w) - 1, V = (1 << p) - 1, b = f; ; b = f) {
      var z = m[Fr(r, f) & cr], J = z >> 4;
      if (f += z & 15, f > o) {
        T(0);
        break;
      }
      if (z || T(2), J < 256)
        t[u++] = J;
      else if (J == 256) {
        b = f, m = null;
        break;
      } else {
        var U = J - 254;
        if (J > 264) {
          var F = J - 257, C = Mr[F];
          U = K(r, f, (1 << C) - 1) + qr[F], f += C;
        }
        var X = g[Fr(r, f) & V], ar = X >> 4;
        X || T(3), f += X & 15;
        var j = we[ar];
        if (ar > 3) {
          var C = kr[ar];
          j += Fr(r, f) & (1 << C) - 1, f += C;
        }
        if (f > o) {
          T(0);
          break;
        }
        h && d(u + 131072);
        var or = u + U;
        if (u < j) {
          var Sr = a - j, pr = Math.min(j, or);
          for (Sr + u < 0 && T(3); u < pr; ++u)
            t[u] = n[Sr + u];
        }
        for (; u < or; ++u)
          t[u] = t[u - j];
      }
    }
    e.l = m, e.p = b, e.b = u, e.f = c, m && (c = 1, e.m = w, e.d = g, e.n = p);
  } while (!c && (h || u < t.length));
  return u != t.length && l ? yr(t, 0, u) : t.subarray(0, u);
}, q = function(r, e, t) {
  t <<= e & 7;
  var n = e / 8 | 0;
  r[n] |= t, r[n + 1] |= t >> 8;
}, hr = function(r, e, t) {
  t <<= e & 7;
  var n = e / 8 | 0;
  r[n] |= t, r[n + 1] |= t >> 8, r[n + 2] |= t >> 16;
}, Ar = function(r, e) {
  for (var t = [], n = 0; n < r.length; ++n)
    r[n] && t.push({ s: n, f: r[n] });
  var i = t.length, a = t.slice();
  if (i <= 1) {
    var o = i && t[0].s, l = new O(o + 1);
    return l[o] = 1, { t: l, l: 1 };
  }
  t.sort(function(W, $) {
    return W.f - $.f;
  }), t.push({ s: -1, f: 25001 });
  var s = t[0], h = t[1], c = 0, f = 1, u = 2;
  for (t[0] = { s: -1, f: s.f + h.f, l: s, r: h }; f != i - 1; )
    s = t[t[c].f < t[u].f ? c++ : u++], h = t[c != f && t[c].f < t[u].f ? c++ : u++], t[f++] = { s: -1, f: s.f + h.f, l: s, r: h };
  for (var m = a[0].s, n = 1; n < i; ++n)
    a[n].s > m && (m = a[n].s);
  var g = new G(m + 1), w = Dr(t[f - 1], g, 0);
  if (w > e) {
    var n = 0, p = 0, d = w - e, B = 1 << d;
    for (a.sort(function($, S) {
      return g[S.s] - g[$.s] || $.f - S.f;
    }); n < i; ++n) {
      var E = a[n].s;
      if (g[E] > e)
        p += B - (1 << w - g[E]), g[E] = e;
      else
        break;
    }
    for (p >>= d; p > 0; ) {
      var L = a[n].s;
      g[L] < e ? p -= 1 << e - g[L]++ - 1 : ++n;
    }
    for (; n >= 0 && p; --n) {
      var x = a[n].s;
      g[x] == e && (--g[x], ++p);
    }
    w = e;
  }
  return { t: new O(g), l: w };
}, Dr = function(r, e, t) {
  return r.s == -1 ? Math.max(Dr(r.l, e, t + 1), Dr(r.r, e, t + 1)) : e[r.s] = t;
}, Gr = function(r) {
  for (var e = r.length; e && !r[--e]; )
    ;
  for (var t = new G(++e), n = 0, i = r[0], a = 1, o = function(s) {
    t[n++] = s;
  }, l = 1; l <= e; ++l)
    if (r[l] == i && l != e)
      ++a;
    else {
      if (!i && a > 2) {
        for (; a > 138; a -= 138)
          o(32754);
        a > 2 && (o(a > 10 ? a - 11 << 5 | 28690 : a - 3 << 5 | 12305), a = 0);
      } else if (a > 3) {
        for (o(i), --a; a > 6; a -= 6)
          o(8304);
        a > 2 && (o(a - 3 << 5 | 8208), a = 0);
      }
      for (; a--; )
        o(i);
      a = 1, i = r[l];
    }
  return { c: t.subarray(0, n), n: e };
}, vr = function(r, e) {
  for (var t = 0, n = 0; n < e.length; ++n)
    t += r[n] * e[n];
  return t;
}, ee = function(r, e, t) {
  var n = t.length, i = Pr(e + 2);
  r[i] = n, r[i + 1] = n >> 8, r[i + 2] = r[i] ^ 255, r[i + 3] = r[i + 1] ^ 255;
  for (var a = 0; a < n; ++a)
    r[i + a + 4] = t[a];
  return (i + 4 + n) * 8;
}, Vr = function(r, e, t, n, i, a, o, l, s, h, c) {
  q(e, c++, t), ++i[256];
  for (var f = Ar(i, 15), u = f.t, m = f.l, g = Ar(a, 15), w = g.t, p = g.l, d = Gr(u), B = d.c, E = d.n, L = Gr(w), x = L.c, W = L.n, $ = new G(19), S = 0; S < B.length; ++S)
    ++$[B[S] & 31];
  for (var S = 0; S < x.length; ++S)
    ++$[x[S] & 31];
  for (var P = Ar($, 7), y = P.t, F = P.l, H = 19; H > 4 && !y[Cr[H - 1]]; --H)
    ;
  var rr = h + 5 << 3, R = vr(i, nr) + vr(a, gr) + o, N = vr(i, u) + vr(a, w) + o + 14 + 3 * H + vr($, y) + 2 * $[16] + 3 * $[17] + 7 * $[18];
  if (s >= 0 && rr <= R && rr <= N)
    return ee(e, c, r.subarray(s, s + h));
  var z, A, I, j;
  if (q(e, c, 1 + (N < R)), c += 2, N < R) {
    z = Z(u, m, 0), A = u, I = Z(w, p, 0), j = w;
    var cr = Z(y, F, 0);
    q(e, c, E - 257), q(e, c + 5, W - 1), q(e, c + 10, H - 4), c += 14;
    for (var S = 0; S < H; ++S)
      q(e, c + 3 * S, y[Cr[S]]);
    c += 3 * H;
    for (var V = [B, x], b = 0; b < 2; ++b)
      for (var J = V[b], S = 0; S < J.length; ++S) {
        var U = J[S] & 31;
        q(e, c, cr[U]), c += y[U], U > 15 && (q(e, c, J[S] >> 5 & 127), c += J[S] >> 12);
      }
  } else
    z = Se, A = nr, I = de, j = gr;
  for (var S = 0; S < l; ++S) {
    var C = n[S];
    if (C > 255) {
      var U = C >> 18 & 31;
      hr(e, c, z[U + 257]), c += A[U + 257], U > 7 && (q(e, c, C >> 23 & 31), c += Mr[U]);
      var X = C & 31;
      hr(e, c, I[X]), c += j[X], X > 3 && (hr(e, c, C >> 5 & 8191), c += kr[X]);
    } else
      hr(e, c, z[C]), c += A[C];
  }
  return hr(e, c, z[256]), c + A[256];
}, xe = /* @__PURE__ */ new Ir([65540, 131080, 131088, 131104, 262176, 1048704, 1048832, 2114560, 2117632]), $e = /* @__PURE__ */ new O(0), Fe = function(r, e, t, n, i, a) {
  var o = a.z == null ? r.length : a.z, l = new O(n + o + 5 * (1 + Math.ceil(o / 7e3)) + i), s = l.subarray(n, l.length - i), h = a.l, c = (a.r || 0) & 7, f = a.w || 0;
  if (e) {
    c && (s[0] = a.r >> 3);
    for (var u = xe[e - 1], m = u >> 13, g = u & 8191, w = (1 << t) - 1, p = a.p || new G(32768), d = a.h || new G(w + 1), B = Math.ceil(t / 3), E = 2 * B, L = function(xr) {
      return (r[xr] ^ r[xr + 1] << B ^ r[xr + 2] << E) & w;
    }, x = new Ir(25e3), W = new G(288), $ = new G(32), S = 0, P = 0, y = a.i || 0, F = 0, H = f; y + 2 < o; ++y) {
      var rr = L(y), R = y & 32767, N = d[rr];
      if (p[R] = N, d[rr] = R, f <= y) {
        var z = o - y;
        if ((S > 7e3 || F > 24576) && (z > 423 || !h)) {
          c = Vr(r, s, 0, x, W, $, P, F, H, y - H, c), F = S = P = 0, H = y;
          for (var A = 0; A < 286; ++A)
            W[A] = 0;
          for (var A = 0; A < 30; ++A)
            $[A] = 0;
        }
        var I = 2, j = 0, cr = g, V = R - N & 32767;
        if (z > 2 && rr == L(y - V))
          for (var b = Math.min(m, z) - 1, J = Math.min(32767, y), U = Math.min(258, z); V <= J && --cr && R != N; ) {
            if (r[y + I] == r[y + I - V]) {
              for (var C = 0; C < U && r[y + C] == r[y + C - V]; ++C)
                ;
              if (C > I) {
                if (I = C, j = V, C > b)
                  break;
                for (var X = Math.min(V, C - 2), ar = 0, A = 0; A < X; ++A) {
                  var or = y - V + A & 32767, Sr = p[or], pr = or - Sr & 32767;
                  pr > ar && (ar = pr, N = or);
                }
              }
            }
            R = N, N = p[R], V += R - N & 32767;
          }
        if (j) {
          x[F++] = 268435456 | Or[I] << 18 | Ur[j];
          var lr = Or[I] & 31, ur = Ur[j] & 31;
          P += Mr[lr] + kr[ur], ++W[257 + lr], ++$[ur], f = y + I, ++S;
        } else
          x[F++] = r[y], ++W[r[y]];
      }
    }
    for (y = Math.max(y, f); y < o; ++y)
      x[F++] = r[y], ++W[r[y]];
    c = Vr(r, s, h, x, W, $, P, F, H, y - H, c), h || (a.r = c & 7 | s[c / 8 | 0] << 3, c -= 7, a.h = d, a.p = p, a.i = y);
  } else {
    for (var dr = Math.max(o, f + h), y = f; y < dr; y += 65535) {
      var Er = y + 65535;
      Er >= o && (s[c / 8 | 0] = h, Er = o), c = ee(s, c + 1, r.subarray(y, Er));
    }
    a.i = o;
  }
  return yr(l, 0, n + Pr(c) + i);
}, Ae = /* @__PURE__ */ (function() {
  for (var r = new Int32Array(256), e = 0; e < 256; ++e) {
    for (var t = e, n = 9; --n; )
      t = (t & 1 && -306674912) ^ t >>> 1;
    r[e] = t;
  }
  return r;
})(), Ce = function() {
  var r = -1;
  return {
    p: function(e) {
      for (var t = r, n = 0; n < e.length; ++n)
        t = Ae[t & 255 ^ e[n]] ^ t >>> 8;
      r = t;
    },
    d: function() {
      return ~r;
    }
  };
}, Oe = function(r, e, t, n, i) {
  if (!i && (i = { l: 1 }, e.dictionary)) {
    var a = e.dictionary.subarray(-32768), o = new O(a.length + r.length);
    o.set(a), o.set(r, a.length), r = o, i.w = a.length;
  }
  return Fe(r, e.level == null ? 6 : e.level, e.mem == null ? i.l ? Math.ceil(Math.max(8, Math.min(13, Math.log(r.length))) * 1.5) : 20 : 12 + e.mem, t, n, i);
}, Rr = function(r, e) {
  var t = {};
  for (var n in r)
    t[n] = r[n];
  for (var n in e)
    t[n] = e[n];
  return t;
}, Q = function(r, e) {
  return r[e] | r[e + 1] << 8;
}, Y = function(r, e) {
  return (r[e] | r[e + 1] << 8 | r[e + 2] << 16 | r[e + 3] << 24) >>> 0;
}, mr = function(r, e) {
  return Y(r, e) + Y(r, e + 4) * 4294967296;
}, D = function(r, e, t) {
  for (; t; ++e)
    r[e] = t, t >>>= 8;
}, tr = function(r, e, t) {
  for (; t; ++e)
    t -= r[e] = t % 256, t /= 256;
};
function Be(r, e) {
  return Oe(r, e || {}, 0, 0);
}
function De(r, e) {
  return Ee(r, { i: 2 }, e && e.out, e && e.dictionary);
}
var te = function(r, e, t, n) {
  for (var i in r) {
    var a = r[i], o = e + i, l = n;
    Array.isArray(a) && (l = Rr(n, a[1]), a = a[0]), ArrayBuffer.isView(a) ? t[o] = [a, l] : (t[o += "/"] = [new O(0), l], te(a, o, t, n));
  }
}, Yr = typeof TextEncoder < "u" && /* @__PURE__ */ new TextEncoder(), Tr = typeof TextDecoder < "u" && /* @__PURE__ */ new TextDecoder(), Te = 0;
try {
  Tr.decode($e, { stream: !0 }), Te = 1;
} catch {
}
var ze = function(r) {
  for (var e = "", t = 0; ; ) {
    var n = r[t++], i = (n > 127) + (n > 223) + (n > 239);
    if (t + i > r.length)
      return { s: e, r: yr(r, t - 1) };
    i ? i == 3 ? (n = ((n & 15) << 18 | (r[t++] & 63) << 12 | (r[t++] & 63) << 6 | r[t++] & 63) - 65536, e += String.fromCharCode(55296 | n >> 10, 56320 | n & 1023)) : i & 1 ? e += String.fromCharCode((n & 31) << 6 | r[t++] & 63) : e += String.fromCharCode((n & 15) << 12 | (r[t++] & 63) << 6 | r[t++] & 63) : e += String.fromCharCode(n);
  }
};
function Kr(r, e) {
  var t;
  if (Yr)
    return Yr.encode(r);
  for (var n = r.length, i = new O(r.length + (r.length >> 1)), a = 0, o = function(h) {
    i[a++] = h;
  }, t = 0; t < n; ++t) {
    if (a + 5 > i.length) {
      var l = new O(a + 8 + (n - t << 1));
      l.set(i), i = l;
    }
    var s = r.charCodeAt(t);
    s < 128 || e ? o(s) : s < 2048 ? (o(192 | s >> 6), o(128 | s & 63)) : s > 55295 && s < 57344 ? (s = 65536 + ((s & 1023) << 10) | r.charCodeAt(++t) & 1023, o(240 | s >> 18), o(128 | s >> 12 & 63), o(128 | s >> 6 & 63), o(128 | s & 63)) : (o(224 | s >> 12), o(128 | s >> 6 & 63), o(128 | s & 63));
  }
  return yr(i, 0, a);
}
function Xr(r, e) {
  if (e) {
    for (var t = "", n = 0; n < r.length; n += 16384)
      t += String.fromCharCode.apply(null, r.subarray(n, n + 16384));
    return t;
  } else {
    if (Tr)
      return Tr.decode(r);
    var i = ze(r), a = i.s, t = i.r;
    return t.length && T(8), a;
  }
}
var je = function(r, e) {
  return e + 30 + Q(r, e + 26) + Q(r, e + 28);
}, We = function(r, e, t) {
  return e ? Xr(r) : t ? t(r) : Xr(r, !0);
}, He = function(r) {
  return new Date((r >> 25) + 1980, (r >> 21 & 15) - 1, r >> 16 & 31, r >> 11 & 31, r >> 5 & 63, (r & 31) << 1);
}, Le = function(r, e, t) {
  var n = Q(r, e + 28), i = Q(r, e + 30), a = We(r.subarray(e + 46, e + 46 + n), Q(r, e + 8) & 2048, t), o = e + 46 + n, l = Ne(r, o, i, Y(r, e + 20), Y(r, e + 24), Y(r, e + 42)), s = l[0], h = l[1], c = l[2];
  return [Q(r, e + 10), He(Y(r, e + 12)), s, h, a, o + i + Q(r, e + 32), Y(r, e + 38), c];
}, Ne = function(r, e, t, n, i, a) {
  var o = n == 4294967295, l = i == 4294967295, s = a == 4294967295, h = e + t, c = o + l + s;
  if (c) {
    for (; e + 4 < h; e += 4 + Q(r, e + 2))
      if (Q(r, e) == 1)
        return [
          o ? mr(r, e + 4 + 8 * l) : n,
          l ? mr(r, e + 4) : i,
          s ? mr(r, e + 4 + 8 * (l + o)) : a,
          1
        ];
  }
  return [n, i, a, 0];
}, ne = function(r) {
  var e = 0;
  if (r)
    for (var t in r) {
      var n = r[t].length;
      e += n + 4;
    }
  return e > 65535 && T(9), e;
}, zr = function(r, e, t) {
  return Math.max(r, e, t) > 4294967295 ? t < 0 ? 20 : 28 : 0;
}, Qr = function(r, e, t, n, i, a, o, l) {
  var s = n.length, h = l && l.length, c = t.extra, f = t.size;
  c && c[1] && T(9), D(r, e, o >= 0 ? 33639248 : 67324752), e += 4, o >= 0 && (r[e++] = 20, r[e++] = t.os), r[e] = 20, e += 2, r[e++] = t.flag << 1 | (a < 0 && 8), r[e++] = i && 8, r[e++] = t.compression, r[e++] = t.compression >> 8;
  var u = new Date(t.mtime == null ? Date.now() : t.mtime), m = u.getFullYear() - 1980;
  if ((m < 0 || m > 119) && T(10), D(r, e, m << 25 | u.getMonth() + 1 << 21 | u.getDate() << 16 | u.getHours() << 11 | u.getMinutes() << 5 | u.getSeconds() >> 1), e += 4, a >= 0) {
    var g = zr(f, a, o);
    if (g) {
      var w = new O(g - 4);
      c = Rr(c || {}, { 1: w }), tr(w, 0, f), tr(w, 8, a), o >= 0 && (tr(w, 16, o), o = 4294967295), f = a = 4294967295;
    }
    D(r, e, t.crc), D(r, e + 4, a), D(r, e + 8, f);
  }
  D(r, e + 12, s), D(r, e + 14, ne(c)), e += 16, o >= 0 && (D(r, e, h), D(r, e + 6, t.attrs), D(r, e + 10, o), e += 14), r.set(n, e), e += s;
  for (var p in c) {
    var d = c[p], B = d.length;
    D(r, e, +p), D(r, e + 2, B), r.set(d, e + 4), e += 4 + B;
  }
  return h && (r.set(l, e), e += h), e;
}, Ie = function(r, e) {
  return r > 65535 || e > 4294967295 ? 98 : 22;
}, Pe = function(r, e, t, n, i, a) {
  (n > 65535 || a > 4294967295) && (D(r, e, 101075792), r[e + 4] = 44, r[e + 12] = r[e + 14] = 45, tr(r, e + 24, n), tr(r, e + 32, n), tr(r, e + 40, i), tr(r, e + 48, a), D(r, e + 56, 117853008), tr(r, e + 64, e + t), r[e + 72] = 1, n = 65535, i = a = 4294967295, e += 76), D(r, e, 101010256), D(r, e + 8, n), D(r, e + 10, n), D(r, e + 12, i), D(r, e + 16, a);
};
function Re(r, e) {
  e || (e = {});
  var t = /* @__PURE__ */ Object.create(null), n = [];
  te(r, "", t, e);
  var i = 0, a = 0;
  for (var o in t) {
    var l = t[o], s = l[0], h = l[1], c = h.level == 0 ? 0 : 8, f = Kr(o), u = f.length, m = h.comment, g = m && Kr(m), w = g ? g.length : 0, p = ne(h.extra);
    u > 65535 && T(11), w > 65535 && T(15);
    var d = c ? Be(s, h) : s, B = d.length, E = Ce();
    E.p(s), n.push(Rr(h, {
      size: s.length,
      crc: E.d(),
      c: d,
      f,
      m: g,
      u: u != o.length || g && m.length != w,
      o: i,
      compression: c
    }));
    var L = 30 + u + p + zr(s.length, B, -1) + B;
    a += L + 46 + u + p + zr(s.length, B, i) + w, i += L;
  }
  for (var x = new O(a + Ie(n.length, i)), W = i, $ = a - i, S = 0; S < n.length; ++S) {
    var f = n[S];
    x.set(f.c, Qr(x, f.o, f, f.f, f.u, f.c.length, -1)), i = Qr(x, i, f, f.f, f.u, f.c.length, f.o, f.m);
  }
  return Pe(x, i, 0, n.length, $, W), x;
}
function Je(r, e) {
  for (var t = /* @__PURE__ */ Object.create(null), n = r.length, i = n - 22; Y(r, i) != 101010256; --i)
    (i < 0 || n - i > 65558) && T(13);
  var a = Q(r, i + 8), o = Y(r, i + 16);
  if (Y(r, i - 20) == 117853008) {
    var l = mr(r, i - 12);
    Y(r, l) == 101075792 && (a = Y(r, l + 32), o = mr(r, l + 48));
  }
  if (!a)
    return t;
  for (var s = e, h = 0; h < a; ++h) {
    var c = Le(r, o, s), f = c[0];
    c[1];
    var u = c[2], m = c[3], g = c[4], w = c[5];
    c[6];
    var p = c[7], d = je(r, p);
    o = w, (o > n || d + u > n || f == 8 && m > u * 1032) && T(13), f ? f == 8 ? t[g] = De(r.subarray(d, d + u), { out: new O(m) }) : T(14, "unknown compression type " + f) : t[g] = yr(r, d, d + u);
  }
  return t;
}
const ie = ".history", Ue = /* @__PURE__ */ new Set([
  ie,
  ".git",
  ".snapshots",
  ".vetd-build",
  "node_modules",
  ".notes.json",
  ".DS_Store"
]), Zr = { name: "Vetta", email: "design@vetta.local" }, Ge = "design.json", Ve = "peek.json", wr = ".vetd-stat-cache.json", Ye = 5, jr = "vetta-history: ";
function _(r) {
  return M(r, ie);
}
function ae(r) {
  return new Uint8Array(r.buffer, r.byteOffset, r.byteLength);
}
function oe(r, e) {
  return M(r, "objects", e.slice(0, 2), e.slice(2));
}
function Ke(r, e) {
  return Nr("sha1").update(`${r} ${e.byteLength}\0`).update(e).digest("hex");
}
function Wr(r, e, t) {
  const n = Buffer.from(`${e} ${t.byteLength}\0`, "utf8"), i = Buffer.concat([n, t]), a = Nr("sha1").update(i).digest("hex"), o = oe(r, a);
  if (v.existsSync(o)) return a;
  v.mkdirSync(sr(o), { recursive: !0 });
  const l = ye(i, { level: 1 }), s = `${o}.${process.pid}.${Math.random().toString(36).slice(2, 8)}.tmp`;
  v.writeFileSync(s, l);
  try {
    v.renameSync(s, o);
  } catch {
    v.rmSync(s, { force: !0 }), v.existsSync(o) || v.writeFileSync(o, l);
  }
  return a;
}
function ir(r, e, t) {
  const n = ge(v.readFileSync(oe(r, e))), i = n.indexOf(0);
  if (i < 0) throw new Error(`corrupt git object: ${e}`);
  const a = n.subarray(0, i).toString("utf8"), o = a.indexOf(" ");
  if (o < 0) throw new Error(`corrupt git object header: ${e}`);
  const l = a.slice(0, o);
  if (t && l !== t)
    throw new Error(`expected git ${t} for ${e}, got ${l}`);
  return { type: l, body: n.subarray(i + 1) };
}
function se(r) {
  const e = [];
  let t = 0;
  for (; t < r.byteLength; ) {
    const n = r.indexOf(32, t);
    if (n < 0) break;
    const i = r.indexOf(0, n + 1);
    if (i < 0 || i + 21 > r.byteLength) break;
    const a = r.subarray(t, n).toString("utf8"), o = r.subarray(n + 1, i).toString("utf8"), l = r.subarray(i + 1, i + 21).toString("hex"), s = a === "40000" || a === "040000";
    e.push({
      mode: s ? "040000" : a.padStart(6, "0"),
      path: o,
      oid: l,
      type: s ? "tree" : "blob"
    }), t = i + 21;
  }
  return e;
}
function Jr(r) {
  const e = r.toString("utf8"), t = e.indexOf(`

`), n = t >= 0 ? e.slice(0, t) : e, i = t >= 0 ? e.slice(t + 2) : "";
  let a = "";
  const o = [];
  let l = 0;
  for (const s of n.split(`
`))
    if (s.startsWith("tree "))
      a = s.slice(5).trim();
    else if (s.startsWith("parent "))
      o.push(s.slice(7).trim());
    else if (s.startsWith("author ")) {
      const h = s.match(/>\s+(\d+)\s+[+-]\d{4}$/);
      h && (l = Number(h[1]));
    }
  return { tree: a, parents: o, timestamp: l, message: i };
}
function Xe(r) {
  const e = r <= 0 ? "+" : "-", t = Math.abs(r), n = String(Math.floor(t / 60)).padStart(2, "0"), i = String(t % 60).padStart(2, "0");
  return `${e}${n}${i}`;
}
function Hr(r) {
  const e = _(r);
  v.existsSync(M(e, "HEAD")) || (v.mkdirSync(M(e, "objects"), { recursive: !0 }), v.mkdirSync(M(e, "refs", "heads"), { recursive: !0 }), v.writeFileSync(M(e, "HEAD"), `ref: refs/heads/main
`, "utf8"), v.writeFileSync(
    M(e, "config"),
    `[core]
	repositoryformatversion = 0
	filemode = true
	bare = false
`,
    "utf8"
  ));
}
function fr(r, e, t = 0) {
  if (t > 8) return null;
  if (/^[0-9a-f]{40}$/i.test(e)) return e.toLowerCase();
  const n = e === "HEAD" ? [M(r, "HEAD")] : [M(r, e), M(r, "refs", "heads", e)];
  for (const a of n) {
    if (!v.existsSync(a)) continue;
    const o = v.readFileSync(a, "utf8").trim();
    if (o.startsWith("ref: "))
      return fr(r, o.slice(5).trim(), t + 1);
    if (/^[0-9a-f]{40}$/i.test(o)) return o.toLowerCase();
  }
  const i = M(r, "packed-refs");
  if (v.existsSync(i)) {
    const a = v.readFileSync(i, "utf8").split(`
`);
    for (const o of a) {
      if (!o || o.startsWith("#") || o.startsWith("^")) continue;
      const [l, s] = o.split(" ");
      if (s === e && l && /^[0-9a-f]{40}$/i.test(l)) return l.toLowerCase();
    }
  }
  return null;
}
function Qe(r, e, t) {
  const n = M(r, e);
  v.mkdirSync(sr(n), { recursive: !0 }), v.writeFileSync(n, `${t}
`, "utf8");
}
function Ze(r) {
  try {
    const e = v.readFileSync(M(r, "HEAD"), "utf8").trim();
    if (e.startsWith("ref: ")) return e.slice(5).trim();
  } catch {
  }
  return "refs/heads/main";
}
function _e(r) {
  return fr(_(r), "HEAD") !== null;
}
function fe(r) {
  const e = [], t = (n) => {
    let i;
    try {
      i = v.readdirSync(M(r, n), { withFileTypes: !0 });
    } catch {
      return;
    }
    for (const a of i) {
      if (!n && Ue.has(a.name)) continue;
      const o = n ? `${n}/${a.name}` : a.name;
      a.isDirectory() ? t(o) : a.isFile() && e.push(o);
    }
  };
  return t(""), e.sort();
}
function ce(r) {
  const e = M(r, wr);
  try {
    const t = v.statSync(e), n = JSON.parse(v.readFileSync(e, "utf8"));
    if (typeof n != "object" || n === null) return { safeBeforeMs: 0, entries: {} };
    const i = n;
    return typeof i.savedAtMs != "number" || typeof i.entries != "object" || i.entries === null ? { safeBeforeMs: 0, entries: {} } : { safeBeforeMs: Math.min(i.savedAtMs, t.mtimeMs, Date.now()) - Ye, entries: i.entries };
  } catch {
    return { safeBeforeMs: 0, entries: {} };
  }
}
function Lr(r, e) {
  const t = { savedAtMs: Date.now(), entries: e };
  try {
    v.writeFileSync(M(r, wr), JSON.stringify(t));
  } catch {
  }
}
function be(r) {
  v.rmSync(M(r, wr), { force: !0 }), v.rmSync(M(r, "index"), { force: !0 });
}
function qe(r, e) {
  return `${r.trim().split(`
`)[0]?.slice(0, 200) || "更新设计"}

${jr}${JSON.stringify(e)}
`;
}
function le(r) {
  const e = r.split(`
`), t = e[0] ?? "", n = e.find((i) => i.startsWith(jr));
  if (!n) return { title: t, trailer: { files: [] } };
  try {
    const i = JSON.parse(n.slice(jr.length));
    if (typeof i != "object" || i === null) return { title: t, trailer: { files: [] } };
    const a = i;
    return {
      title: t,
      trailer: {
        files: Array.isArray(a.files) ? a.files.filter((o) => typeof o == "string") : [],
        restoredFrom: typeof a.restoredFrom == "string" ? a.restoredFrom : void 0
      }
    };
  } catch {
    return { title: t, trailer: { files: [] } };
  }
}
function ue(r, e) {
  const t = fr(r, e);
  if (!t) throw new Error(`commit not found: ${e}`);
  const { body: n } = ir(r, t, "commit"), i = Jr(n), a = /* @__PURE__ */ new Map(), o = (l, s) => {
    const { body: h } = ir(r, l, "tree");
    for (const c of se(h)) {
      const f = s ? `${s}/${c.path}` : c.path;
      c.type === "tree" ? o(c.oid, f) : a.set(f, { oid: c.oid, mode: c.mode });
    }
  };
  return o(i.tree, ""), a;
}
function he(r) {
  const e = _(r), t = fr(e, "HEAD"), n = t ? ue(e, t) : /* @__PURE__ */ new Map(), i = ce(e), a = fe(r), o = /* @__PURE__ */ new Map(), l = {};
  let s = !1;
  const h = process.platform === "win32";
  for (const f of a) {
    const u = M(r, f);
    let m;
    try {
      m = v.statSync(u);
    } catch {
      continue;
    }
    const g = i.entries[f];
    let w, p = null;
    g && g.mtimeMs === m.mtimeMs && g.size === m.size && m.mtimeMs < i.safeBeforeMs ? w = g.oid : (p = v.readFileSync(u), w = Ke("blob", p), s = !0);
    const d = n.get(f)?.mode ?? (!h && (m.mode & 73) !== 0 ? "100755" : "100644");
    o.set(f, { oid: w, mode: d, buf: p }), l[f] = { mtimeMs: m.mtimeMs, size: m.size, oid: w };
  }
  if (!s) {
    for (const f of Object.keys(i.entries))
      if (!o.has(f)) {
        s = !0;
        break;
      }
  }
  const c = [];
  for (const [f, u] of o)
    n.get(f)?.oid !== u.oid && c.push(f);
  for (const f of n.keys())
    o.has(f) || c.push(f);
  return c.sort(), { headOid: t, headEntries: n, workEntries: o, changed: c, nextCacheEntries: l, cacheDirty: s };
}
function rt(r, e) {
  const t = r.type === "tree" ? `${r.path}/` : r.path, n = e.type === "tree" ? `${e.path}/` : e.path;
  return t < n ? -1 : t > n ? 1 : 0;
}
function et(r, e) {
  e.sort(rt);
  const t = [];
  for (const n of e) {
    const i = n.type === "tree" ? "40000" : n.mode.replace(/^0+/, "");
    t.push(Buffer.from(`${i} ${n.path}\0`, "utf8")), t.push(Buffer.from(n.oid, "hex"));
  }
  return Wr(r, "tree", Buffer.concat(t));
}
function tt(r, e) {
  const t = { files: [], dirs: /* @__PURE__ */ new Map() };
  for (const [i, a] of e) {
    const o = i.split("/");
    let l = t;
    for (let s = 0; s < o.length - 1; s += 1) {
      const h = o[s];
      let c = l.dirs.get(h);
      c || (c = { files: [], dirs: /* @__PURE__ */ new Map() }, l.dirs.set(h, c)), l = c;
    }
    l.files.push({ name: o[o.length - 1], oid: a.oid, mode: a.mode });
  }
  const n = (i) => {
    const a = i.files.map((o) => ({
      mode: o.mode,
      path: o.name,
      oid: o.oid,
      type: "blob"
    }));
    for (const [o, l] of i.dirs)
      a.push({
        mode: "040000",
        path: o,
        oid: n(l),
        type: "tree"
      });
    return et(r, a);
  };
  return n(t);
}
function ve(r, e, t, n = !1) {
  const i = _(r);
  Hr(r);
  const a = he(r);
  if (a.changed.length === 0 || n && a.changed.every((g) => g === Ge))
    return a.cacheDirty && Lr(i, a.nextCacheEntries), null;
  for (const [g, w] of a.workEntries)
    if (a.headEntries.get(g)?.oid !== w.oid) {
      const p = w.buf ?? v.readFileSync(M(r, g));
      Wr(i, "blob", p);
    }
  const o = tt(i, a.workEntries), l = qe(e, { files: a.changed, restoredFrom: t }), s = Date.now(), h = Math.floor(s / 1e3), c = Xe(new Date(s).getTimezoneOffset()), f = `${Zr.name} <${Zr.email}> ${h} ${c}`, u = [`tree ${o}`];
  a.headOid && u.push(`parent ${a.headOid}`), u.push(`author ${f}`, `committer ${f}`, "", l);
  const m = Wr(i, "commit", Buffer.from(u.join(`
`), "utf8"));
  return Qe(i, Ze(i), m), Lr(i, a.nextCacheEntries), { sha: m, title: le(l).title, timestamp: s, files: a.changed, restoredFrom: t };
}
function nt(r, e) {
  const t = _(r);
  let n = fr(t, "HEAD");
  const i = [];
  for (; n && i.length < e; ) {
    const { body: a } = ir(t, n, "commit"), o = Jr(a), { title: l, trailer: s } = le(o.message);
    i.push({
      sha: n,
      title: l,
      timestamp: o.timestamp * 1e3,
      files: s.files,
      restoredFrom: s.restoredFrom
    }), n = o.parents[0] ?? null;
  }
  return i;
}
function it(r, e) {
  let t = sr(e);
  for (; t !== r && t.startsWith(r); ) {
    try {
      if (v.readdirSync(t).length > 0) break;
      v.rmdirSync(t);
    } catch {
      break;
    }
    t = sr(t);
  }
}
function me(r, e) {
  const t = _(r), n = ue(t, e), i = fe(r), a = ce(t), o = new Set(i);
  for (const s of i)
    if (!n.has(s)) {
      const h = M(r, s);
      v.rmSync(h, { force: !0 }), it(r, h);
    }
  const l = process.platform === "win32";
  for (const [s, h] of n) {
    if (o.has(s))
      try {
        const u = v.statSync(M(r, s)), m = a.entries[s];
        if (m && m.mtimeMs === u.mtimeMs && m.size === u.size && u.mtimeMs < a.safeBeforeMs && m.oid === h.oid)
          continue;
      } catch {
      }
    const { body: c } = ir(t, h.oid, "blob"), f = M(r, s);
    v.mkdirSync(sr(f), { recursive: !0 }), v.writeFileSync(f, c), !l && h.mode === "100755" && v.chmodSync(f, 493);
  }
  be(t);
}
function at(r, e, t) {
  return me(r, e), ve(r, t, e);
}
function ot(r, e) {
  me(r, e);
}
function st(r, e, t) {
  try {
    const n = _(r), i = fr(n, e);
    if (!i) return null;
    const { body: a } = ir(n, i, "commit");
    let o = Jr(a).tree;
    const l = t.replaceAll("\\", "/").replace(/^\/+/, "").split("/").filter(Boolean);
    for (let s = 0; s < l.length; s += 1) {
      const h = l[s], { body: c } = ir(n, o, "tree"), f = se(c).find((u) => u.path === h);
      if (!f) return null;
      if (s === l.length - 1)
        return f.type !== "blob" ? null : ir(n, f.oid, "blob").body.toString("utf8");
      if (f.type !== "tree") return null;
      o = f.oid;
    }
    return null;
  } catch {
    return null;
  }
}
function yt(r) {
  return Nr("sha1").update(r).digest("hex").slice(0, 12);
}
function ft(r, e) {
  const t = _(r);
  if (!v.existsSync(t)) return 0;
  const n = {}, i = (o) => {
    for (const l of v.readdirSync(M(t, o), { withFileTypes: !0 })) {
      const s = o ? `${o}/${l.name}` : l.name;
      if (!(s === "thumbs" || s.startsWith("thumbs/")) && !(s === Ve || s === wr)) {
        if (l.isDirectory())
          i(s);
        else if (l.isFile()) {
          const h = ae(v.readFileSync(M(t, s)));
          n[s] = [h, { level: s.startsWith("objects/") ? 0 : 1 }];
        }
      }
    }
  };
  i("");
  const a = Re(n);
  return v.writeFileSync(e, a), a.byteLength;
}
function ct(r, e) {
  const t = _(r);
  if (v.existsSync(M(t, "HEAD"))) return 0;
  const n = Je(ae(v.readFileSync(e)));
  let i = 0;
  for (const [a, o] of Object.entries(n)) {
    if (a.endsWith("/") || a === wr) continue;
    const l = M(t, a);
    v.mkdirSync(sr(l), { recursive: !0 }), v.writeFileSync(l, o), i++;
  }
  return i;
}
function lt(r) {
  switch (r.cmd) {
    case "init":
      return Hr(r.dir), { initialized: !0, hasCommits: _e(r.dir) };
    case "commit": {
      const e = ve(r.dir, r.title ?? "更新设计", void 0, r.skipManifestOnly === !0);
      return { committed: e !== null, commit: e };
    }
    case "log":
      return { commits: nt(r.dir, r.limit ?? 100) };
    case "restore": {
      if (!r.sha) throw new Error("restore requires sha");
      const e = at(r.dir, r.sha, r.title ?? "恢复到历史版本");
      return { committed: e !== null, commit: e };
    }
    case "pack": {
      if (!r.out) throw new Error("pack requires out");
      return { size: ft(r.dir, r.out) };
    }
    case "unpack": {
      if (!r.from) throw new Error("unpack requires from");
      return { files: ct(r.dir, r.from) };
    }
    case "status": {
      Hr(r.dir);
      const e = he(r.dir);
      return e.cacheDirty && Lr(_(r.dir), e.nextCacheEntries), { changed: e.changed, dirty: e.changed.length > 0, files: e.changed };
    }
    case "checkout": {
      if (!r.sha) throw new Error("checkout requires sha");
      return ot(r.dir, r.sha), { checkedOut: r.sha };
    }
    case "show": {
      if (!r.sha || !r.filepath) throw new Error("show requires sha and filepath");
      return { content: st(r.dir, r.sha, r.filepath) };
    }
    default:
      throw new Error(`unknown command: ${r.cmd}`);
  }
}
function ut() {
  const r = process.argv[2];
  if (!r) {
    process.stdout.write(`${JSON.stringify({ ok: !1, error: "missing request" })}
`), process.exitCode = 1;
    return;
  }
  try {
    const e = JSON.parse(r), t = lt(e);
    process.stdout.write(`${JSON.stringify({ ok: !0, ...t })}
`);
  } catch (e) {
    const t = e instanceof Error ? e.message : String(e);
    process.stdout.write(`${JSON.stringify({ ok: !1, error: t })}
`), process.exitCode = 1;
  }
}
ut();
export {
  yt as contentDigest
};
