// Linke Spur: die eigene Kamera. Belichtet das Bild wie eine echte, verwischt,
// was sich bewegt, lässt Lampen strahlen und spiegelt sie auf nasser Straße.
//
// Licht steht überall in Bildschirmwerten vor der Belichtung (gBasis macht aus
// den Werten des Spiels solche). Wege stehen in Bruchteilen des Bildes.

#define HIMMEL 5e4
#define HDR(uv) (min(max(txBild.SampleLevel(samLinearClamp, uv, 0).rgb, 0), 60) * gBasis)

float hell(float3 c) { return dot(c, float3(0.2126, 0.7152, 0.0722)); }

// gleichmäßiges Rauschen, ruhiger als Zufall
float korn(float2 p) { return frac(52.9829189 * frac(dot(p, float2(0.06711056, 0.00583715)))); }

float tiefe(float d, float4 linse) { return d >= 1 ? 6e4 : linse.z * linse.w / (linse.w - d * (linse.w - linse.z)); }

// Blickrichtung eines Bildpunkts: rechts, oben, vorn
float3 strahl(float2 uv, float4 linse) { return float3((uv.x * 2 - 1) * linse.x, (1 - uv.y * 2) * linse.y, 1); }
float2 bildort(float3 p, float4 linse) { return float2(0.5, 0.5) + float2(p.x / linse.x, -p.y / linse.y) * 0.5 / max(p.z, 0.05); }

#ifdef TEMPO //------------------------------------------------- wohin sich jeder Punkt bewegt

// Punkt im Auto? Dann gilt dessen Bewegung statt der Kamerafahrt.
void wagen(int nr, float4 mitte, float4 seite, float4 vorn, float4 fahrt, float3 dSeite, float3 dVorn, float3 p, inout float3 weg, inout float art) {
  float3 q = p - mitte.xyz;
  float a = dot(q, seite.xyz), b = dot(q, vorn.xyz);
  float3 h = q - a * seite.xyz - b * vorn.xyz;
  if (nr < gZahl && abs(a) < mitte.w && abs(b) < vorn.w && dot(h, h) < seite.w * seite.w) {
    weg = fahrt.xyz + a * dSeite + b * dVorn;
    art = fahrt.w;
  }
}
#define WAGEN(i) wagen(i, gMitte##i, gSeite##i, gVorn##i, gFahrt##i, gDreh##i, gRoll##i, p, weg, art);

float4 main(PS_IN pin) {
  float4 d = txTiefe.GatherRed(samPointClamp, pin.Tex);
  float z = tiefe(min(min(d.x, d.y), min(d.z, d.w)), gLinse);
  float himmel = z > HIMMEL ? 1 : 0;
  float3 p = strahl(pin.Tex, gLinse) * z, weg = 0;
  float art = 0;
  [branch] if (z < gWeit) {
    WAGEN(0) WAGEN(1) WAGEN(2) WAGEN(3) WAGEN(4) WAGEN(5) WAGEN(6) WAGEN(7)
  }
  float3 v = p - weg;
  float s = himmel ? 0 : 1;
  v = float3(dot(gAlt1.xyz, v) + gAlt1.w * s, dot(gAlt2.xyz, v) + gAlt2.w * s, dot(gAlt3.xyz, v) + gAlt3.w * s);
  float2 w = v.z < 0.05 ? 0 : (pin.Tex - bildort(v, gLinse)) * gVerschluss;
  if (art > 1.5) w *= gEigen;
  float2 r = abs(pin.Tex - float2(0.5, 0)) - gRueck;                      // hier liegt der Rückspiegel über dem Bild
  if (max(r.x, r.y) < 0) { w = 0; art = 2; }
  float l = length(w * float2(gSeiten, 1));
  w *= min(1, gLaenge / max(l, 1e-6));
  return float4(w, z, art);
}

#elif defined(KACHEL) //--------------------------------------- größte Bewegung je Kachel

float2 main(PS_IN pin) {
  float2 m = 0;
  float best = 0;
  int2 at = int2(pin.PosH.xy) * 16;
  for (int y = 1; y < 16; y += 2) for (int x = 1; x < 16; x += 2) {
    float2 v = txTempo.Load(int3(at + int2(x, y), 0)).xy;
    float l = dot(v, v);
    if (l > best) { best = l; m = v; }
  }
  return m;
}

#elif defined(NACHBAR) //-------------------------------------- und in der Umgebung der Kachel

float2 main(PS_IN pin) {
  float2 m = 0;
  float best = 0;
  for (int y = -RING; y <= RING; ++y) for (int x = -RING; x <= RING; ++x) {
    float2 v = txKachel.Load(int3(int2(pin.PosH.xy) + int2(x, y), 0)).xy;
    float l = dot(v, v);
    if (l > best) { best = l; m = v; }
  }
  return m;
}

#elif defined(KLEIN) //---------------------------------------- halbiert das Bild, ohne dass kleine Lampen flackern

#if KLEIN == 1
  #define L(x, y) HDR(pin.Tex + gPixel * float2(x, y))
  float gew(float3 c) { return 1 / (1 + hell(c) * gZahm); }
#elif KLEIN == 3
  // Nur was heller ist als Weiß, strahlt, und auch die hellste Lampe nur begrenzt.
  // Das wird hier einmal entschieden: Danach verteilt sich das Licht nur noch, ohne Rand.
  float3 knie(float3 c) {
    float l = hell(c) * gKnie;
    return c * l * l / ((1 + l * l) * (1 + l * 0.05));
  }
  #define L(x, y) knie(txBild.SampleLevel(samLinearClamp, pin.Tex + gPixel * float2(x, y), 0).rgb)
  float gew(float3 c) { return 1; }
#else
  #define L(x, y) txBild.SampleLevel(samLinearClamp, pin.Tex + gPixel * float2(x, y), 0).rgb
  float gew(float3 c) { return 1; }
#endif

float3 main(PS_IN pin) {
  float3 m = 0;
  float n = 0;
  float3 a = L(-1, -1), b = L(1, -1), c = L(-1, 1), d = L(1, 1);
  float w;
  w = gew(a); m += a * w; n += w;
  w = gew(b); m += b * w; n += w;
  w = gew(c); m += c * w; n += w;
  w = gew(d); m += d * w; n += w;
  m *= 0.5; n *= 0.5;
  a = L(-2, -2); b = L(2, -2); c = L(-2, 2); d = L(2, 2);
  float3 e = L(0, 0), f = L(-2, 0), g = L(2, 0), h = L(0, -2), i = L(0, 2);
  w = gew(e) * 0.5; m += e * w; n += w;
  w = 0.25;
  m += (f * gew(f) + g * gew(g) + h * gew(h) + i * gew(i)) * w; n += (gew(f) + gew(g) + gew(h) + gew(i)) * w;
  w = 0.125;
  m += (a * gew(a) + b * gew(b) + c * gew(c) + d * gew(d)) * w; n += (gew(a) + gew(b) + gew(c) + gew(d)) * w;
  return m / n;
}

#elif defined(GROSS) //---------------------------------------- und wieder groß: alle Weiten zusammen sind der Lichtschein

#define WEIT(o) txWeit.SampleLevel(samLinearClamp, pin.Tex + o, 0).rgb

float3 main(PS_IN pin) {
  float4 o = float4(gPixel, -gPixel.x, 0);
  float3 s = WEIT(0) * 4 + (WEIT(o.xw) + WEIT(o.zw) + WEIT(o.wy) + WEIT(-o.wy)) * 2 + WEIT(o.xy) + WEIT(o.zy) + WEIT(-o.xy) + WEIT(-o.zy);
  return lerp(txNah.SampleLevel(samLinearClamp, pin.Tex, 0).rgb, s / 16, gMisch);
}

#elif defined(MESSEN) //--------------------------------------- wie hell ist es: links die Summe, rechts das Gewicht

float main(PS_IN pin) {
  uint2 k = uint2(pin.PosH.xy);
  float2 ecke = float2(k.x % 4, k.y) / 4;
  float summe = 0, menge = 0;
  for (int y = 0; y < 12; ++y) for (int x = 0; x < 12; ++x) {
    float2 uv = ecke + (float2(x, y) + 0.5) / 48;
    float4 t = txTempo.SampleLevel(samPointClamp, uv, 0);
    float2 d = (uv - float2(0.5, 0.52)) * float2(1.5, 1.7);
    float g = exp(-dot(d, d) * 2.2) + 0.12;
    g *= t.z > HIMMEL ? 0.3 : t.w > 1.5 ? 0.04 : 1;
    float3 c = txBild.SampleLevel(samLinearClamp, uv, 0).rgb;
    summe += g * log(hell(c) + 1e-5);
    menge += g;
  }
  return (k.x < 4 ? summe : menge) / 144;
}

#elif defined(LUFT) //----------------------------------------- Licht in nasser Luft: der Himmel, aber ohne die Lampen davor

float3 main(PS_IN pin) {
  float2 ort = float2(0.2 + pin.Tex.x * 0.6, 0.04 + pin.Tex.y * 0.42);
  float3 s = 0;
  float n = 0;
  for (int y = -4; y <= 4; ++y) for (int x = -4; x <= 4; ++x) {
    float3 c = txBild.SampleLevel(samLinearClamp, ort + float2(x, y) * float2(0.045, 0.04), 0).rgb;
    float l = hell(c) * gZahm;
    float g = exp(-(x * x + y * y) * 0.09) / (1 + l * l);
    s += c * g;
    n += g;
  }
  return s / max(n, 1e-6);
}

#elif defined(STRAHLEN) //------------------------------------- Sonnenstrahlen zwischen Bäumen und Brücken

float3 main(PS_IN pin) {
  float2 d = (gSonne.xy - pin.Tex) * gSonne.z;
  float3 s = 0;
  float n = korn(pin.PosH.xy);
  for (int i = 0; i < 12; ++i) {
    float2 uv = pin.Tex + d * ((i + n) / 12);
    #if STRAHLEN == 1
      float3 c = txBild.SampleLevel(samLinearBorder0, uv, 0).rgb;
      float2 r = (uv - gSonne.xy) * float2(gSeiten, 1);
      s += txTempo.SampleLevel(samPointClamp, uv, 0).z > HIMMEL ? min(c, gGrenze) * exp(-dot(r, r) * 9) : 0;
    #else
      s += txBild.SampleLevel(samLinearClamp, uv, 0).rgb;
    #endif
  }
  return s / 12;
}

#elif defined(NASS) //----------------------------------------- Spiegelung auf nasser Straße, halbe Auflösung

float2 rausch(float2 p) { return txRauschen.SampleLevel(samLinear, float3(p, 0.37), 0).xy; }
float weitweg(float2 uv) { return txTempo.SampleLevel(samPointClamp, uv, 0).z; }
float3 punkt(float2 uv) { return strahl(uv, gLinse) * weitweg(uv); }

// Farbe, die die nasse Straße an diesem Punkt zurückwirft
float3 spiegelung(float2 tex, float2 pos, float3 p, float3 oben, float pfuetze) {
  float3 v = normalize(p), s = reflect(v, oben);
  float q = 1 - saturate(-dot(v, oben));
  float fresnel = 0.02 + 0.98 * q * q * q * q * q;

  // Strahl durchs Bild verfolgen
  float weit = 0.35 + p.z * 0.02, treffer = 0;
  float wachs = pow(abs(220 / weit), 1.0 / SCHRITTE);
  float vor = 0, lang = weit * (0.6 + 0.8 * korn(pos + gWurf));
  float2 uv = tex;
  [loop] for (int i = 0; i < SCHRITTE; ++i) {
    float3 x = p + s * lang;
    uv = bildort(x, gLinse);
    if (x.z < 0.1 || any(uv != saturate(uv))) break;
    float4 da = txTempo.SampleLevel(samPointClamp, uv, 0);
    if (x.z > da.z && (x.z - da.z < (lang - vor) * 1.4 + 0.5 || da.w > 0.5)) { treffer = 1; break; } // Autos sind massiv
    vor = lang;
    lang *= wachs;
  }
  float a = vor, b = lang;
  [loop] for (int j = 0; j < 4 && treffer > 0; ++j) {
    float m = (a + b) * 0.5;
    float3 x = p + s * m;
    uv = bildort(x, gLinse);
    if (x.z > weitweg(uv)) b = m; else a = m;
  }
  if (treffer == 0) { // daneben: der Himmel in dieser Richtung
    float3 fern = p + s * 4000;
    uv = fern.z > 1 ? bildort(fern, gLinse) : float2(tex.x, 0.05);
    uv = float2(clamp(uv.x, 0.02, 0.98), clamp(uv.y, 0.03, 0.97));
    if (weitweg(uv) < 60) uv.y = 0.04;
  }
  float rand = treffer > 0 ? smoothstep(0, 0.06, min(uv.x, 1 - uv.x)) * smoothstep(0, 0.05, uv.y) : 1;
  float3 glatt = lerp(txBild4.SampleLevel(samLinearClamp, float2(uv.x, max(uv.y, 0.03)), 0).rgb, txBild1.SampleLevel(samLinearClamp, uv, 0).rgb, rand);

  // Rauer Asphalt zieht jede Lampe senkrecht in die Länge
  float hoehe = max(tex.y - uv.y, 0.02), menge = 0, w = korn(pos.yx + gWurf);
  float3 rau = 0;
  for (int k = 0; k < 6; ++k) {
    float f = (k + w) / 6;
    float2 u = float2(uv.x + (korn(pos * 1.7 + k * 5.3) - 0.5) * hoehe * 0.05, max(tex.y - hoehe * (0.12 + 1.75 * f), 0.01));
    float g = exp(-2.2 * abs(f - 0.5)) * (weitweg(u) > p.z * 0.96 ? 1 : 0.02);
    float3 c;
    if (k < 2) c = txBild2.SampleLevel(samLinearClamp, u, 0).rgb; else c = txBild3.SampleLevel(samLinearClamp, u, 0).rgb;
    rau += c * g;
    menge += g;
  }
  rau /= max(menge, 1e-3);
  return lerp(rau, glatt, 0.12 + 0.83 * pfuetze) * lerp(fresnel * 0.55 + 0.035, fresnel * 0.92 + 0.03, pfuetze);
}

float4 main(PS_IN pin) {
  float4 t = txTempo.SampleLevel(samPointClamp, pin.Tex, 0), c = float4(0, 0, 0, 1);
  [branch] if (t.z < 260 && t.w < 0.5) {
    // Nur was flach liegt, ist Straße: mit den Nachbarn vergleichen, je Seite dem näheren
    float3 p = strahl(pin.Tex, gLinse) * t.z;
    float2 o = 1 / gHalb;
    float3 x0 = punkt(pin.Tex + float2(o.x, 0)) - p, x1 = p - punkt(pin.Tex - float2(o.x, 0));
    float3 y0 = punkt(pin.Tex + float2(0, o.y)) - p, y1 = p - punkt(pin.Tex - float2(0, o.y));
    float3 n = normalize(cross(abs(x0.z) < abs(x1.z) ? x0 : x1, abs(y0.z) < abs(y1.z) ? y0 : y1));
    float3 eigen = txBild1.SampleLevel(samLinearClamp, pin.Tex, 0).rgb;
    float gras = saturate((eigen.g - max(eigen.r, eigen.b) * 1.03) / (eigen.g + 1e-5) * 9);
    float da = smoothstep(0.9, 0.975, abs(dot(n, gOben))) * (1 - gras) * smoothstep(260, 140, t.z) * gNass.x;
    [branch] if (da > 0.01) {
      // Pfützen liegen fest auf der Welt
      float2 boden = float2(dot(p, gWelt1.xyz) + gWelt1.w, dot(p, gWelt2.xyz) + gWelt2.w);
      float pfuetze = smoothstep(gNass.y, gNass.y + 0.07, rausch(boden / 37).x * 0.6 + rausch(boden / 11.3).x * 0.4);
      float2 welle = (rausch(boden / 1.9 + gZeit * 0.021) - rausch(boden / 1.7 - gZeit * 0.017)) * gNass.z;
      float3 oben = normalize(gOben + (gWeltX * welle.x + gWeltZ * welle.y) * (0.25 + pfuetze) * 0.05);
      c = float4(spiegelung(pin.Tex, pin.PosH.xy, p, oben, pfuetze) * da, lerp(1, lerp(0.56, 0.36, pfuetze), da));
    }
  }
  return c;
}

#elif defined(BILD) || defined(SPIEGEL) //--------------------- Belichten, Film, Farben

// Kräftiges Licht läuft auf Film in die Nachbarfarben: Bremslichter bekommen einen
// gelben Kern, Neon wird weiß statt bunt.
float3 film(float3 c) {
  c = float3(dot(c, float3(0.93, 0.055, 0.015)), dot(c, float3(0.075, 0.89, 0.035)), dot(c, float3(0.022, 0.07, 0.908)));
  float3 x = pow(max(c, 0), gKurve.x);
  return x / (pow(x, gKurve.y) * gKurve.z + gKurve.w);
}

float3 farben(float3 c) {
  float l = hell(c);
  float gruen = max(c.g - max(c.r, c.b), 0);
  c += float3(0.24, -0.5, 0.04) * gruen * gFarbe.y;                    // Spielgras wird olivgrün
  float hoch = max(c.r, max(c.g, c.b)), satt = (hoch - min(c.r, min(c.g, c.b))) / (hoch + 1e-4);
  float rot = saturate((c.r - max(c.g, c.b)) / (hoch + 1e-4) * 2.2);
  c = max(lerp(hell(c).xxx, c, gFarbe.x * (1 - gFarbe.z * satt * (1 - 0.85 * rot))), 0);
  c *= lerp(gDunkel, gHell, smoothstep(0, 0.75, sqrt(l)));
  return c;
}

float3 fertig(float3 c, float2 uv, float rausch) {
  c = farben(film(c));
  c = pow(saturate(c), 1 / 2.2);
  c = lerp(c, c * c * (3 - 2 * c), gFarbe.w);
  c = c * (1 - gGrund) + gGrund * float3(0.8, 0.95, 1.15);
  return saturate(c + (rausch - 0.5) * (gKoernung * (1 - 0.7 * hell(c)) + 0.004));
}

#ifdef SPIEGEL

float4 main(float4 c, float2 uv) {
  return float4(fertig(max(c.rgb, 0) * gBasis * gLicht, uv, 0.5), 1);
}

#else

float zufall(float2 p, float z) {
  float3 q = frac(float3(p.xyx) * 0.1031 + z);
  q += dot(q, q.yzx + 33.33);
  return frac((q.x + q.y) * q.z);
}

float vorn(float a, float b) { return saturate(1 - (a - b) / (0.02 * min(a, b) + 0.12)); } // 1: a liegt vor b

#if TROPFEN
// Tropfen auf der Scheibe: xy verbiegt den Blick, z ist der Rand
float3 tropfen(float2 uv, float zeit, float dicht) {
  float3 e = 0;
  for (int i = 0; i < TROPFEN; ++i) {
    float n = 9 + 8 * i;
    float2 p = uv * float2(gSeiten, 1) * n;
    p.y -= gLauf * (0.25 + 0.2 * i) * n;                                // Fahrtwind drückt sie hoch, Schwerkraft zieht sie runter
    float2 k = floor(p);
    p.y += zufall(k.xx, 3.1 * i) * 5;
    k = floor(p);
    float2 h = float2(zufall(k, 1.7 + i), zufall(k, 5.3 + i));
    float leben = frac(zeit * 0.13 * (0.6 + h.x) + h.y);
    float gr = (0.07 + 0.19 * h.x * h.x * h.x) * smoothstep(0, 0.08, leben) * smoothstep(1, 0.7, leben);
    float2 m = float2(0.5, 0.5) + (h - 0.5) * (0.96 - 2.5 * gr);
    float2 d = frac(p) - m;
    d.x += sin(d.y * 19 + h.y * 40) * gr * 0.16;                        // nicht kreisrund
    d.y *= 0.82;
    float r = length(d);
    float an = zufall(k, 9.1 + i) < dicht && r < gr ? 1 : 0;
    float f = r / max(gr, 1e-3);
    e.xy += an * d / max(gr, 1e-3) * f * (0.06 / (1 + i * 0.5));
    e.z = max(e.z, an * smoothstep(0.55, 1, f));
  }
  return e;
}

// Regenfäden in drei Entfernungen
float faeden(float2 uv, float zeit, float zmax) {
  float s = 0;
  for (int i = 0; i < 3; ++i) {
    float weit = 3 + i * 5;
    float2 q = uv * float2(gSeiten, 1);
    q.x += q.y * gWind;
    q *= float2(26 + 22 * i, 1.6 + 0.9 * i);
    q.y -= zeit * (7.5 - i * 1.6);
    float2 k = floor(q);
    q.y += frac(sin(k.x * 127.1 + i * 311.7) * 4375.85) * 9;             // jede Bahn fällt für sich
    k = floor(q);
    float a = zufall(k, 4.4 + i);
    float2 f = frac(q) - float2(0.5 + (zufall(k, 7.7 + i) - 0.5) * 0.7, 0.5);
    s += (a < 0.34 ? 1 : 0) * smoothstep(0.075, 0, abs(f.x)) * smoothstep(0.5, 0.1, abs(f.y)) * (zmax > weit ? 1 : 0) * (0.5 - 0.12 * i);
  }
  return s;
}
#endif

float4 main(PS_IN pin) {
  float2 uv = pin.Tex, groesse = gGroesse;
  float n = korn(pin.PosH.xy + gWurf);
  float4 t = txTempo.SampleLevel(samPointClamp, uv, 0);
  float glas = 0;

  #if TROPFEN
    // Im Cockpit sitzen sie auf der Frontscheibe, draußen auf der Linse
    [branch] if (gRegen.x > 0.01 && t.w < 1.5) {
      float3 d = tropfen(uv, gZeit, gRegen.x);
      uv = saturate(uv + d.xy);
      glas = d.z * 0.35;
      t = txTempo.SampleLevel(samPointClamp, uv, 0);
    }
  #endif

  float2 mitte = uv - 0.5;
  float rand = dot(mitte, mitte) * 2;
  float3 c = HDR(uv);
  #if SAUM
    float2 o = mitte * rand * gSaum;
    c.r = HDR(uv - o).r;
    c.b = HDR(uv + o).b;
  #endif
  float3 halb = txBild1.SampleLevel(samLinearClamp, uv, 0).rgb;
  float3 grob = txBild3.SampleLevel(samLinearClamp, uv, 0).rgb;
  float schaerfe = clamp(pow(abs((hell(c) + 1e-4) / (hell(halb) + 1e-4)), gSchaerfe.x), 0.75, 1.35)
                 * clamp(pow(abs((hell(halb) + 1e-4) / (hell(grob) + 1e-4)), gSchaerfe.y), 0.75, 1.3);
  #if NASSE
    float4 w = txNass.SampleLevel(samLinearClamp, uv, 0);
    c = c * w.a + w.rgb;
  #endif

  #if TAPS
    // Verwischen: Taps entlang der größten Bewegung der Umgebung. Ein Tap zählt nur,
    // wenn seine Farbe wirklich bis hierher gewischt wäre.
    float2 vn = txKachel.SampleLevel(samPointClamp, uv + (float2(n, korn(pin.PosH.yx + 17)) - 0.5) * gKachel, 0).xy;
    float ln = length(vn * groesse) * 0.5;
    [branch] if (ln > 0.75) {
      float lc = max(length(t.xy * groesse) * 0.5, 0.5);
      float g = max(1.4 / lc, 0.05);
      float3 klar = c * schaerfe, s = klar * g;
      for (int i = 0; i < TAPS; ++i) {
        float k = (i + n) / TAPS * 2 - 1;
        bool selbst = (i & 1) && lc > 0.9; // jeder zweite entlang der eigenen Bewegung, sonst punktet ein langsames Auto vor schneller Straße
        float2 at = uv + (selbst ? t.xy : vn) * 0.5 * k;
        float weit = abs(k) * (selbst ? lc : ln);
        float4 t2 = txTempo.SampleLevel(samPointClamp, at, 0);
        float ls = max(length(t2.xy * groesse) * 0.5, 0.5);
        float a = vorn(t2.z, t.z) * saturate(1.3 - weit / ls) + vorn(t.z, t2.z) * saturate(1.3 - weit / lc)
                + (1 - smoothstep(0.95 * ls, 1.05 * ls + 0.5, weit)) * (1 - smoothstep(0.95 * lc, 1.05 * lc + 0.5, weit)) * 2;
        a *= any(at != saturate(at)) ? 0 : 1;
        float3 f = txBild1.SampleLevel(samLinearClamp, at, 0).rgb;
        #if NASSE
          float4 w2 = txNass.SampleLevel(samLinearClamp, at, 0);
          f = f * w2.a + w2.rgb;
        #endif
        s += lerp(klar, f, saturate(weit - 0.75)) * a; // ganz nah zählt das scharfe Bild, sonst punkten die Kanten
        g += a;
      }
      s /= g;
      c = lerp(klar, s, saturate(ln - 0.75));
    } else c *= schaerfe;
  #else
    c *= schaerfe;
  #endif

  // Lichtschein: enger Kern, weiter Hof, rot wie auf Film
  float2 e = gWeich;
  float3 nah = txSchein.SampleLevel(samLinearClamp, uv, 0).rgb;
  float3 fern = (txHof.SampleLevel(samLinearClamp, uv + e, 0).rgb + txHof.SampleLevel(samLinearClamp, uv - e, 0).rgb
    + txHof.SampleLevel(samLinearClamp, uv + float2(e.x, -e.y), 0).rgb + txHof.SampleLevel(samLinearClamp, uv + float2(-e.x, e.y), 0).rgb) * 0.25;
  float3 schein = nah * gSchein.x + fern * (float3(1, 0.3, 0.07) * gSchein.y + gSchein.z);
  c += schein;
  #if STRAHL
    c += txStrahl.SampleLevel(samLinearClamp, uv, 0).rgb * gSonnenfarbe * (1 - exp(-t.z * 0.011)); // erst weit weg ist genug Luft dazwischen
  #endif

  #if TROPFEN
    [branch] if (gRegen.y > 0.01) {
      float z = tiefe(txTiefe.SampleLevel(samPointClamp, uv, 0).x, gLinse); // volle Auflösung, sonst gibt es Treppchen an Bäumen
      float3 luft = txLuft.SampleLevel(samLinearClamp, uv, 0).rgb;
      float f = t.w > 1.5 ? 0 : faeden(uv, gZeit, z) * gRegen.y;
      c = lerp(c, luft * 1.5 + nah * 0.6, saturate(f * 0.32));
      c = lerp(c, luft + schein * 1.4, t.w > 1.5 ? 0 : 1 - exp(-min(z, 1500) * gRegen.z)); // nasse Luft verschluckt die Ferne, nicht den Schein der Lampen
    }
    c *= 1 - glas;
  #endif

  c *= gLicht * (1 - gVignette * smoothstep(0.1, 1.1, rand));
  return float4(fertig(c, uv, zufall(pin.PosH.xy, gWurf * 0.013)), 1);
}

#endif
#endif
