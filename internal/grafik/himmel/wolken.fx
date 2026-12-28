// Linke Spur: Wolken.
//
// Der ganze Himmel wird in Streifen in ein quadratisches Bild gerechnet, die
// Kuppel (KUPPEL). Das dauert ein paar Sekunden und kostet je Frame fast
// nichts. Jeder Frame legt dann nur noch das fertige Bild über den Himmel
// (AUFTRAG), auch in Spiegeln und Reflexionen. SCHATTEN wirft Schatten auf die
// Landschaft, SONDE misst, ob gerade eine Wolke vor der Sonne steht.
//
// Längen in Metern. Helligkeiten wie im Wetterskript vor der Belichtung.

#define ERDE 6371e3
#define RAND 1.0266 // die Kuppel reicht 1,5 Grad unter den Horizont
#define ENGE 0.62   // je kleiner, desto feiner am Horizont

float3 kuppelRichtung(float2 uv) {
  float2 q = uv * 2 - 1;
  float2 p = float2(q.x + q.y, q.x - q.y) * 0.5;
  float r = abs(p.x) + abs(p.y);
  float w = RAND * (1 - pow(saturate(1 - r), 1 / ENGE));
  float2 a = p / max(length(p), 1e-6);
  float n = 1 / (1 + w * w);
  return float3(a.x * 2 * w * n, (1 - w * w) * n, a.y * 2 * w * n);
}

float2 kuppelUV(float3 d) {
  float w = length(d.xz) / max(1 + d.y, 0.1);
  float r = 1 - pow(saturate(1 - w / RAND), ENGE);
  float2 p = d.xz * (r / max(abs(d.x) + abs(d.z), 1e-6));
  return float2(p.x + p.y, p.x - p.y) * 0.5 + 0.5;
}

// Weg entlang der Blickrichtung, bis man dh höher ist. Mit Erdkrümmung.
float wegBis(float dh, float dy) {
  float k = (1 - dy * dy) / ERDE;
  return 2 * dh / (dy + sqrt(max(dy * dy + 2 * dh * k, 1e-9)));
}

float hoeheNach(float t, float dy) {
  return t * dy + t * t * (1 - dy * dy) * (0.5 / ERDE);
}

#if defined(KUPPEL) || defined(SCHATTEN)

// Ob das Rauschen sich in der Höhe wiederholt, hängt vom Sampler ab. Gefaltet
// passt es immer.
float4 rausch(float3 p) {
  return txRauschen.SampleLevel(samLinearSimple, float3(p.xz, abs(frac(p.y * 0.5) * 2 - 1) * 0.98 + 0.01), 0);
}

// x: wie dicht der Himmel über einer Stelle zu ist. y: wie weit die Unterseite
// dort nach oben gebeult ist. Beides 0 bis 1.
float2 karte(float2 p) {
  float a = txRauschen.SampleLevel(samLinearSimple, float3(p / 48e3, 0.23), 0).a;
  float b = txRauschen.SampleLevel(samLinearSimple, float3(float2(3 * p.x + 4 * p.y, 4 * p.x - 3 * p.y) / 120e3, 0.71), 0).a;
  float c = txRauschen.SampleLevel(samLinearSimple, float3(p / 5700, 0.52), 0).g;
  return float2(saturate((a * 0.6 + b * 0.4 + (c - 0.5) * gRand - gSchwelle) * gFlanke), c);
}

// Dichte 0 bis 1. h ist die Höhe in der Schicht, k kommt aus karte().
// fein: 0 nur die Grundform, 1 mit Beulen, 2 mit allen Fransen.
float dichte(float3 q, float h, float2 karte, int fein) {
  float k = karte.x;
  h -= karte.y * gBauch;
  if (h <= 0) return 0;
  float gipfel = lerp(lerp(0.40, 1, k * k), 0.45 + 0.55 * k, gFlach);
  float profil = saturate(h * lerp(11, 5, gFlach)) * saturate((gipfel - h) / (gipfel * lerp(0.75, 0.4, gFlach)));
  float form = rausch(float3(q.x, q.y * 0.9 + 700, q.z) / gKorn).r;
  float schwelle = lerp(0.98, gFuell, k);
  float d = saturate((form * profil - schwelle) / (1 - schwelle));
  if (fein > 0 && d > 0) {
    float hoch = saturate(h * 7);
    float e = rausch(q / 1500 + float3(0, gZeit * 0.004, 0)).g * 0.62 + 0.19;
    if (fein > 1) e += (rausch(q / 500 + float3(0, gZeit * 0.012, 0)).b - 0.5) * 0.38 * hoch;
    e = lerp(1 - e, e, hoch); // unten ausgefranst, oben Blumenkohl
    float s = (1 - e) * gZahn;
    d = saturate((d - s) / (1 - s));
  }
  return saturate(d * gKante);
}

#endif

#ifdef KUPPEL

float hg(float c, float g) {
  float a = 1 + g * g - 2 * g * c;
  return (1 - g * g) / (4 * 3.14159265 * a * sqrt(a));
}

// Streuung in drei Stufen: jede ist schwächer, breiter und dringt tiefer ein.
// So bleiben dicke Wolken innen hell, wie echte.
float streuung(float tau, float c) {
  float s = 0, a = 1, b = 1, g = 1;
  for (int i = 0; i < 3; ++i) {
    s += a * exp(-tau * b) * lerp(hg(c, -0.18 * g), hg(c, 0.82 * g), 0.55);
    a *= 0.62;
    b *= 0.28;
    g *= 0.5;
  }
  return s;
}

float4 main(PS_IN pin) {
  float2 uv = pin.PosH.xy / gGroesse;
  float3 dir = kuppelRichtung(uv);

  float unten = gHoehen.x - gHoehen.z, oben = gHoehen.y - gHoehen.z;
  float t0 = unten > 0 ? wegBis(unten, dir.y) : 0;
  float t1 = min(wegBis(oben, dir.y), 90e3);
  float c = dot(dir, gSonne);
  float dicke = gHoehen.y - gHoehen.x;

  float3 licht = 0;
  float durch = 1, deckung = 0;

  // Erst in großen Schritten bis zur Wolke, dann in kleinen zum Rand, dann den
  // Rand genau suchen. So beginnt jedes Pixel gleich tief und nichts rauscht.
  float t = t0;
  bool nah = false, drin = false;
  int leer = 0, tief = 0;
  float3 letztes = 0;
  [loop] for (int i = 0; i < SCHRITTE; ++i) {
    if (t > t1 || durch < 0.015) break;
    float grob = max(110, t * 0.0125), klein = max(24, t * 0.003) * (1 + tief * 0.07); // innen reichen größere Schritte
    float3 q;
    float h;
    float2 k;
    #define ORT(t) h = (hoeheNach(t, dir.y) - unten) / dicke; q = float3(dir.x * (t) + gVersatz.x, h * dicke, dir.z * (t) + gVersatz.y); k = karte(q.xz);
    ORT(t)
    if (!nah) {
      if (k.x > 0 && dichte(q, h, k, 0) > 0) {
        nah = true;
        drin = false;
        leer = tief = 0;
        t = max(t - grob, t0);
      } else {
        t += k.x > 0 ? grob : grob * 1.5;
      }
      continue;
    }
    int fein = t < 24e3 ? 2 : 1;
    float d = dichte(q, h, k, fein);
    if (d > 0.002) {
      leer = 0;
      if (!drin) {
        drin = true;
        float a = max(t - klein, t0), b = t;
        for (int n = 0; n < 4; ++n) {
          float m = (a + b) * 0.5;
          ORT(m)
          if (dichte(q, h, k, fein) > 0.002) b = m;
          else a = m;
        }
        t = b + klein * 0.5;
        continue;
      }
      float3 l = gBoden * exp(-h * dicke / 420);
      if (gSonnenfarbe.r > 1e-5) {
        // Weg des Sonnenlichts durch die Wolke
        float tau = 0, s = 40, weg = 0;
        for (int j = 0; j < LICHT; ++j) {
          weg += s * 0.5;
          float3 p = q + gSonne * weg;
          float hp = p.y / dicke;
          if (hp > 1 || hp < 0) break;
          tau += dichte(p, hp, j < 2 ? k : karte(p.xz), j < 3 ? 1 : 0) * s;
          weg += s * 0.5;
          s *= 1.85;
        }
        l += gSonnenfarbe * (streuung(tau * gDichte, c) * 12.566 * (1 - 0.5 * exp(-d * 6)));
      }
      // Weg des Himmelslichts von oben: dünne Stellen leuchten, dicke sind dunkel
      float auf = dichte(q + float3(0, 90, 0), h + 90 / dicke, k, 0) * 180 + dichte(q + float3(0, 380, 0), h + 380 / dicke, k, 0) * 400;
      // Eine geschlossene Decke ist verschieden dick, zur Sonne hin heller
      float decke = rausch(float3(q.x / 13e3, 0.35, q.z / 13e3)).r * 0.42 + rausch(float3(q.x / 4100, 0.8, q.z / 4100)).r * 0.36
        + rausch(float3(q.x / 1500, 0.1, q.z / 1500)).g * 0.22;
      decke = lerp(1, exp2((decke - 0.6) * -gDecke), gFlach);
      l += gHimmelOben * (decke * (1 + gHof * pow(c * 0.5 + 0.5, 4)) / (1 + auf * gDichte * 0.11));

      float tr = exp(-d * gDichte * klein);
      float luft = exp(-t / gHoehen.w);
      licht += l * (durch * (1 - tr) * luft);
      deckung += durch * (1 - tr) * luft;
      durch *= tr;
      letztes = l * luft;
      ++tief;
    } else {
      drin = false;
      if (++leer > 6) nah = false;
    }
    t += klein;
  }

  // Reichen die Schritte nicht, ist der Rest so wie das letzte Stück
  if (drin && t < t1) {
    float rest = durch * saturate(tief * 0.1 - 0.5);
    licht += letztes * rest;
    deckung += rest * exp(-t / gHoehen.w);
    durch -= rest;
  }

  // Schleier ganz oben, vom Wind gezogen
  if (gSchleier > 0.001 && durch > 0.02) {
    float th = wegBis(9200 - gHoehen.z, dir.y);
    float2 p = dir.xz * th + gVersatz.zw;
    float2 w = float2(p.x * gWind.x + p.y * gWind.y, p.y * gWind.x - p.x * gWind.y);
    float2 krumm = float2(rausch(float3(p.x / 41e3, 0.3, p.y / 41e3)).a, rausch(float3(p.x / 41e3, 0.9, p.y / 41e3)).a) - 0.5;
    w += krumm * 7e3;
    float grob = rausch(float3(p.x / 96e3, 0.6, p.y / 96e3)).a;
    float faden = rausch(float3(w.x / 34e3, 0.4, w.y / 6.5e3)).a * 0.5 + rausch(float3(w.x / 11e3, 1.1, w.y / 2.3e3)).r * 0.32
      + rausch(float3(w.x / 3.9e3, 0.15, w.y / 0.9e3)).r * 0.18;
    float a = saturate((grob * 0.6 + faden * 0.8 - (1.2 - gSchleier * 0.8)) * 1.3);
    a = a * a * (3 - 2 * a) * 0.66 * min(1, gSchleier * 2);
    float luft = exp(-th / (gHoehen.w * 2.2));
    float3 l = gSonneOben * (0.36 + 2.4 * lerp(hg(c, 0.1), hg(c, 0.78), 0.5)) + gHimmelOben * 0.8;
    licht += l * (a * luft * durch);
    deckung += a * luft * durch;
  }

  return float4(min(licht, 4e3), saturate(deckung));
}

#endif

#ifdef AUFTRAG

// Holt ein Kuppelbild so, wie es von hier aus und nach dem Wind aussieht.
float4 hole(Texture2D tx, float3 dir, float weg, float3 fahrt) {
  return tx.SampleLevel(samLinearClamp, kuppelUV(normalize(dir * weg + fahrt)), 0);
}

float4 main(PS_IN pin) {
  float3 dir = normalize(mul(float4(pin.Tex, 1, 1), gTexToCamera).xyz);
  clip(dir.y + 0.02);
  float weg = wegBis(gMitte, max(dir.y, 0));
  float4 w = lerp(hole(txKuppelA, dir, weg, gFahrtA), hole(txKuppelB, dir, weg, gFahrtB), gBlende);
  clip(w.a - 0.0005);

  // Der Dunst vor der Wolke lässt Himmel durch, die Wolke selbst nicht.
  float luft = exp(-weg / gHoehen.w);
  float dicht = saturate(w.a / luft);

  #ifdef FEIN
    // Ränder nachschärfen: feiner, als das Kuppelbild auflöst
    float2 q = dir.xz * weg + gVersatz.xy;
    float n = txRauschen.SampleLevel(samLinearSimple, float3(q / 420, 0.4), 0).g * 0.6
      + txRauschen.SampleLevel(samLinearSimple, float3(q / 170, 0.6), 0).b * 0.4;
    float neu = saturate(dicht + (n - 0.5) * 1.6 * dicht * (1 - dicht) * saturate(2 - weg / 9e3));
    w *= neu / max(dicht, 1e-4);
    dicht = neu;
  #endif

  // Unter einer geschlossenen Decke ist auch die Luft davor dunkel
  w += float4(gDunst.rgb, 1) * ((dicht - w.a) * gDunst.a);
  // Die Sonnenscheibe darf der Dunst nicht durchlassen, sie stünde sonst vor
  // der Wolke.
  float voll = max(0, dicht * 1.02 - w.a) * smoothstep(0.99990, 0.99996, dot(dir, gSonne));
  w += float4(gSonnenhof, 1) * min(voll, 1 - w.a);
  // Nebel und Regen decken die Wolken zu wie den Himmel dahinter.
  w *= saturate(1 - gNebel.x - gNebel.y * pow(saturate(1 - dir.y), gNebel.z)) * gDeckung;
  float nah = saturate(dot(dir, gBlitzOrt) * 0.5 + 0.5);
  w.rgb = (w.rgb + gBlitz * (w.a * pow(nah, 7))) * gMainBrightnessMult;
  return w;
}

#endif

#ifdef SCHATTEN

// Zu jedem Punkt der Schattenkarte gehört eine Linie Richtung Sonne. Wo sie
// durch die Wolken geht, ist Schatten.
float main(PS_IN pin) {
  float4 a = mul(float4(pin.Tex, 0, 1), gTexToCamera), b = mul(float4(pin.Tex, 1, 1), gTexToCamera);
  float3 p = a.xyz / a.w, r = b.xyz / b.w - p;
  if (abs(r.y) < 1e-4) return gUmkehr;
  float dicke = gHoehen.y - gHoehen.x, tau = 0;
  for (int i = 0; i < 6; ++i) {
    float h = (i + 0.5) / 6;
    float2 q = p.xz + r.xz * ((gHoehen.x - gHoehen.z + h * dicke - p.y) / r.y) + gVersatz.xy;
    float2 k = karte(q);
    if (k.x > 0) tau += dichte(float3(q.x, h * dicke, q.y), h, k, 1);
  }
  tau *= dicke / 6 * gDichte * 0.35 / max(abs(normalize(r).y), 0.2);
  return abs(gUmkehr - (1 - exp(-tau)) * gStaerke);
}

#endif

#ifdef SONDE

// Rot: wie weit eine Wolke vor der Sonne steht. Grün: ob das Rauschen schon
// geladen ist.
float4 main(PS_IN pin) {
  float3 seite = normalize(cross(gSonne, float3(0.3, 1, 0.2))), hoch = cross(seite, gSonne);
  float a = 0;
  for (uint i = 0; i < 9; ++i) {
    float2 o = (float2(i % 3, i / 3) - 1) * 0.012;
    float3 d = normalize(gSonne + seite * o.x + hoch * o.y);
    float weg = wegBis(gMitte, max(d.y, 0));
    a += txKuppelB.SampleLevel(samLinearClamp, kuppelUV(normalize(d * weg + gFahrtB)), 0).a / exp(-weg / gHoehen.w);
  }
  return float4(saturate(a / 9), txRauschen.SampleLevel(samLinearSimple, float3(0.5, 0.5, 0.5), 0).r, 0, 1);
}

#endif
