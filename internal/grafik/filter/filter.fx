// Linke Spur: der ganze Look in einem Durchgang. Lichtschein und Schärfe lesen
// die verkleinerten Stufen des Bildes, das spart eigene Weichzeichner.
//
// Alles zwischen den beiden Marken benutzt auch die Vorschau im Launcher.
#define TAP(uv, lod) txInput.SampleLevel(samLinearClamp, uv, lod).rgb
#define NOISE(uv) txNoise.SampleLevel(samLinearSimple, uv, 0.0)

//<<<
float hell(float3 c) { return dot(c, float3(0.2126, 0.7152, 0.0722)); }

// weich vergrößert: vier Lesungen statt einer, sonst sieht man Kästchen
float3 weich(float2 uv, float2 o, float stufe) {
  return (TAP(uv + o, stufe) + TAP(uv - o, stufe) + TAP(uv + float2(o.x, -o.y), stufe) + TAP(uv - float2(o.x, -o.y), stufe)) * 0.25;
}

float3 look(float2 uv) {
  float2 d = uv - float2(0.5, 0.5);
  float rand = dot(d, d) * 2.0;                      // 0 in der Mitte, 1 in den Ecken
  float4 n = NOISE(uv * gKoernung + gWurf);

  float3 c = TAP(uv, 0.0);
  if (gSaum > 0.0) {                                 // Farbsaum wie bei einer echten Linse
    float2 o = d * rand * gSaum;
    c.r = TAP(uv - o, 0.0).r;
    c.b = TAP(uv + o, 0.0).b;
  }
  if (gSchaerfe > 0.0) {
    float3 k = (c - TAP(uv, 1.0)) * gSchaerfe;
    c += clamp(k, float3(-0.07, -0.07, -0.07), float3(0.07, 0.07, 0.07));
  }
  c = max(c, float3(0.0, 0.0, 0.0));
  c *= c;                                            // rechnen im Licht, nicht in Bildschirmwerten

  float2 q = float2(0.3, 0.7);                       // Mittel übers ganze Bild
  float mittel = hell(TAP(q.xx, 8.0 + gStufe) + TAP(q.xy, 8.0 + gStufe) + TAP(q.yx, 8.0 + gStufe) + TAP(q.yy, 8.0 + gStufe)) * 0.25;
  float tag = smoothstep(0.02, 0.22, mittel);        // 0 nachts, 1 am Tag
  if (gSchein + gHof + gTiefe > 0.0) {               // Licht, das über Kanten läuft
    float2 s = gPixel * exp2(gStufe);
    float3 a = TAP(uv + (n.xy - 0.5) * s * 8.0, 3.0 + gStufe);
    float3 b = weich(uv, s * 16.0, 5.0 + gStufe);
    float3 e = weich(uv, s * 64.0, 7.0 + gStufe);
    a *= a; b *= b; e *= e;
    c *= pow(clamp(sqrt(hell(c) * hell(e)), 0.002, 1.0), gTiefe * smoothstep(0.12, 0.5, mittel));   // knapp belichtet: Helles hält, der Rest sinkt ab
    float3 g = a * a * 0.9 + b * smoothstep(0.0, 0.35, hell(b)) * 1.1 + e * 0.7;
    c += g * gSchein * lerp(1.0, 0.18, tag);
    c += e * float3(1.0, 0.84, 0.58) * gDunst * tag;  // tiefe Sonne legt warmen Dunst übers Bild
    c += b * float3(1.0, 0.58, 0.34) * smoothstep(0.25, 0.9, hell(b)) * gHof * saturate(1.0 - 1.6 * hell(c));   // warmer Hof an hellen Kanten wie auf Film
  }

  float l = hell(c);
  c *= gLicht * (1.0 + gNacht * (1.0 - tag) * exp(-l * 14.0));
  c *= lerp(gSchatten, gLichter, saturate(sqrt(max(l, 0.0)) * 1.15));

  float gruen = max(c.g - max(c.r, c.b), 0.0) * gGruen;     // grelles Spielgras wird zu echtem
  c += float3(0.22, -0.55, 0.05) * gruen;

  l = hell(c);
  float hoch = max(c.r, max(c.g, c.b)), satt = (hoch - min(c.r, min(c.g, c.b))) / (hoch + 0.001);
  float rot = saturate((c.r - max(c.g, c.b)) / (hoch + 0.001) * 2.5);
  c = max(lerp(float3(l, l, l), c, gFarbe * (1.0 - gMatt * satt * (1.0 - 0.75 * rot))), float3(0.0, 0.0, 0.0));   // Bonbonfarben werden matt, Lack und Bremslichter bleiben rot
  float3 oben = max(c - 0.4, float3(0.0, 0.0, 0.0));
  c = lerp(c / (1.0 + max(c - 0.82, float3(0.0, 0.0, 0.0)) * 0.55), c - oben + 0.5 * (1.0 - exp(-2.0 * oben)), gRolle);     // helle Stellen laufen weich aus
  c = saturate(sqrt(c));

  c = lerp(c, c * c * (3.0 - 2.0 * c), gKontrast);
  c *= 1.0 - gVignette * smoothstep(0.12, 1.05, rand);
  c = c * (1.0 - gSchwarz) + gSchwarz * float3(0.86, 0.96, 1.1) * 0.55;
  c += (n.zzz - 0.5) * gKorn * (1.0 - 0.65 * hell(c));
  return saturate(c);
}
//>>>

float4 main(PS_IN pin) {
  return float4(look(pin.Tex), 1.0);
}
