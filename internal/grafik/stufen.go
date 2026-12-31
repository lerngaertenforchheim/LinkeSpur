package grafik

import (
	"cmp"
	"slices"
	"strconv"
)

// Stufe ist ein fertiger Satz Einstellungen für das Spiel und den Custom
// Shaders Patch.
type Stufe struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Text string `json:"text"`
	FSR  int    `json:"fsr"` // Schärfe-Hochrechnung, die dazu passt. 0 = aus
}

var Stufen = []Stufe{
	{"sparsam", "Sparsam", "Alte oder schwache PCs. Kurze Schatten, wenige Lichter, kein Gras.", 67},
	{"schnell", "Schnell", "Hohe FPS mit viel Verkehr. Spart da, wo es beim Fahren keiner sieht.", 0},
	{"schoen", "Schön", "Spiegelungen auf der Straße, Licht im Nebel, weiche Kanten. Braucht eine gute Grafikkarte.", 0},
	{"foto", "Foto", "Alles an, für Bilder und Videos. Zum Fahren nur mit einem sehr starken PC.", 0},
}

const (
	video   = "video.ini"
	adjust  = "extension/graphics_adjustments.ini"
	extra   = "extension/extra_fx.ini"
	grass   = "extension/grass_fx.ini"
	shadows = "extension/smart_shadows.ini"
	mirror  = "extension/smart_mirror.ini"
	parts   = "extension/particles_fx.ini"
	reflect = "extension/reflections_fx.ini"
	lights  = "extension/lighting_fx.ini"
	rain    = "extension/rain_fx.ini"
	weather = "extension/weather_fx.ini"
	general = "extension/general.ini"
	dxgi    = "extension/dxgi_tweaks.ini"
	skids   = "extension/skidmarks_fx.ini"
	screen  = "extension/windscreen_fx.ini"
	discs   = "extension/brakedisc_fx.ini"
	tyres   = "extension/tyres_fx.ini"
	jagd    = "extension/chaser_camera.ini"
	nacken  = "extension/neck.ini"
)

// Einstellungen eines Himmels liegen unter seinem Namen.
const (
	stilOrdner = "extension/state/lua/wfx_impl/"
	stilEnde   = "__settings.ini"
)

type wert struct{ file, sec, key, val string }

// karte ist, was die Grafikkarte über das Übliche hinaus kann.
type karte struct {
	rtx    int    // Reihe: 20 bis 50, 0 keine RTX
	neural string // NVIDIAs Datei für DLSS 5
}

// guete nennt je Verfahren zum Hochrechnen den Schlüssel für die Auflösung.
var guete = []string{"QUALITY2", "QUALITY", "QUALITY_NIS", "QUALITY_DLSS", "QUALITY_LINEAR", "QUALITY_FSR2", "QUALITY_OPTISCALER", "QUALITY_FSR3", "QUALITY_SGSR1", "QUALITY_SGSR2", "QUALITY_XESS", "QUALITY_XESS2", "QUALITY_FSR34"}

// tafel: je Zeile ein Schlüssel und seine Werte in den vier Stufen. Ein leerer
// Wert lässt stehen, was der Spieler selbst eingestellt hat. Im Verkehr bremst
// fast immer der Prozessor, und der leidet unter allem, wofür die Autos noch
// einmal gezeichnet werden: Schatten, Spiegel, Spiegelungen im Lack, Lichter.
// Deshalb sparen die unteren Stufen zuerst dort. Schatten, Spiegelungen, Nach-
// bearbeitung und die Optimierungen folgen der FPS-Anleitung der ARC-Community:
// https://arcmite.github.io/arc-website/guides/other/fps-guide.html
var tafel = [][7]string{
	{video, "VIDEO", "AASAMPLES", "1", "2", "2", "4"},
	{video, "VIDEO", "ANISOTROPIC", "8", "16", "16", "16"},
	{video, "VIDEO", "SHADOW_MAP_SIZE", "512", "1024", "2048", "4096"},
	{video, "ASSETTOCORSA", "WORLD_DETAIL", "2", "3", "4", "5"},
	{video, "EFFECTS", "MOTION_BLUR", "0", "0", "0", "0"},
	{video, "EFFECTS", "RENDER_SMOKE_IN_MIRROR", "0", "0", "0", "1"},
	{video, "EFFECTS", "SMOKE", "1", "2", "3", "4"},
	{video, "POST_PROCESS", "ENABLED", "1", "1", "1", "1"},
	{video, "POST_PROCESS", "QUALITY", "1", "3", "4", "5"},
	{video, "POST_PROCESS", "GLARE", "1", "3", "4", "5"},
	{video, "POST_PROCESS", "DOF", "0", "0", "0", "4"},
	{video, "POST_PROCESS", "RAYS_OF_GOD", "0", "1", "1", "1"},
	{video, "POST_PROCESS", "HEAT_SHIMMER", "0", "0", "0", "0"},
	{video, "POST_PROCESS", "FXAA", "1", "1", "1", "1"},
	{video, "MIRROR", "HQ", "0", "1", "1", "1"},
	{video, "MIRROR", "SIZE", "256", "512", "1024", "1024"},
	{video, "CUBEMAP", "SIZE", "512", "512", "1024", "1024"},
	{video, "CUBEMAP", "FACES_PER_FRAME", "1", "2", "2", "2"},
	{video, "CUBEMAP", "FARPLANE", "300", "500", "800", "1500"},

	{adjust, "LODS", "CARS_DISTANCE_MULT", "0.5", "0.7", "1", "1.6"},
	{adjust, "LODS", "TRACK_DISTANCE_MULT", "0.7", "0.85", "1", "1.4"},
	{adjust, "LODS", "TREES_DISTANCE_MULT", "0.6", "0.8", "1", "1.5"},
	{adjust, "LODS", "DRIVER_LR_FIX", "1", "1", "1", "0"},
	{adjust, "LODS", "FALLBACK_LODS", "1", "1", "0", "0"},
	{adjust, "LODS", "LODLESS_LIMIT", "12", "20", "40", "80"},
	{adjust, "LODS", "HIDE_DISTANT_DRIVERS", "1", "1", "1", "0"},
	{adjust, "TWEAKS", "USE_VIRTUAL_MIRROR_MASKING", "1", "1", "0", "0"},
	{adjust, "COLOR_BUFFER", "FULL_RESOLUTION", "0", "1", "1", "1"},

	{extra, "BASIC", "ENABLED", "0", "0", "1", "1"},
	{extra, "MOTION_BLUR", "ENABLED", "", "", "0", "1"},
	{extra, "MOTION_BLUR", "MULT", "", "", "", "0.35"},
	{extra, "TAA", "ENABLED", "", "", "1", "1"},
	{extra, "SSLR", "ENABLED", "", "", "1", "1"},
	{extra, "SSLR", "TRACING_QUALITY3", "", "", "3", "3"},
	{extra, "SSLR", "STEPS_SIMPLE", "", "", "28", "48"},
	{extra, "SSLR", "SCALE", "", "", "0.5", "1"},
	{extra, "SSLR", "EXTRA_SPECULARS", "", "", "1", "1"},
	{extra, "ASSAO", "ENABLED", "", "", "0", "0"},
	{extra, "HBAO", "ENABLED", "", "", "0", "1"},
	{extra, "SSAO", "ENABLED2", "", "", "0", "0"},
	{extra, "SS_LIGHTING", "ENABLED", "", "", "1", "1"},
	{extra, "SS_LIGHTING", "SCALE", "", "", "0.5", "1"},
	{extra, "LIGHT_BOUNCE", "CARS", "", "", "0", "1"},
	{extra, "VOLUMETRIC_LIGHTS", "ENABLED", "", "", "1", "1"},
	{extra, "VOLUMETRIC_LIGHTS", "SCALE", "", "", "0.1", "0.2"},
	{extra, "FOG_BLUR", "ENABLED", "", "", "1", "1"},

	{grass, "BASIC", "ENABLED", "0", "1", "1", "1"},
	{grass, "BASIC", "QUALITY", "0", "1", "2", "3"},

	{shadows, "BASIC", "AUTOMATIC_SPLITS_DISTANCE", "80", "120", "200", "250"},
	{shadows, "CUSTOM_SHADOW_MATRICES", "FOURTH_CASCADE", "0", "0", "1", "1"},

	{mirror, "PERFORMANCE", "COMPACT_FORMAT", "1", "1", "0", "0"},
	{mirror, "PERFORMANCE", "SKIP_FRAMES", "1", "1", "0", "0"},
	{mirror, "REAL_MIRRORS", "ENABLED", "0", "0", "", ""},

	{parts, "SMOKE", "USE_DOWNSCALING", "1", "1", "0", "0"},
	{parts, "SMOKE", "QUANTITY_SCALE", "0.5", "0.75", "1", "1"},
	{parts, "SMOKE", "SIMPLIFIED_SHADING", "1", "0", "0", "0"},
	{parts, "SMOKE", "LONG_LASTING_SMOKE", "0", "0", "1", "1"},
	{parts, "SMOKE", "CAST_SHADOWS", "0", "0", "1", "1"},
	{parts, "SMOKE", "CAST_AMBIENT_SHADOWS", "0", "0", "1", "1"},
	{parts, "SMOKE", "SHOW_IN_MIRRORS", "0", "0", "1", "1"},
	{parts, "SPARKS", "ENABLED", "0", "", "", ""},
	{parts, "SPARKS", "LIMIT", "8000", "15000", "40000", "40000"},
	{parts, "FIREWORKS", "ENABLED", "0", "0", "", ""},
	{parts, "PIECES", "ENABLED", "0", "", "", ""},
	{parts, "PIECES", "LIMIT", "10000", "25000", "60000", "60000"},
	{parts, "PIECES", "CAST_SHADOWS", "0", "0", "1", "1"},
	{parts, "PIECES", "SHOW_IN_MIRRORS", "0", "0", "1", "1"},

	{reflect, "MAIN_CUBEMAP", "REPROJECT_PARTIAL", "1", "1", "1", "1"},
	{reflect, "MAIN_CUBEMAP", "RESOLUTION2", "512", "512", "512", "1024"},
	{reflect, "LOCAL_CUBEMAPS_CARS2", "ALLOW_DYNAMIC", "0", "0", "1", "1"},
	{reflect, "LOCAL_CUBEMAPS_TRACKS2", "ALLOW_DYNAMIC", "0", "0", "1", "1"},

	{lights, "PERFORMANCE", "CARS_WITH_LIGHTS", "6", "10", "16", "30"},
	{lights, "PERFORMANCE", "DISABLE_MIRRORING", "1", "0", "0", "0"},
	{lights, "PERFORMANCE", "DISABLE_MIRRORING_FIRSTPERSON", "1", "1", "0", "0"},
	{lights, "PERFORMANCE", "ENABLE_TREES_LIGHTING", "0", "1", "1", "1"},
	{lights, "PERFORMANCE", "ENABLE_REARVIEWMIRROR_LIGHT", "0", "0", "1", "1"},
	{lights, "PERFORMANCE", "ENABLE_REFLECTION_LIGHT", "0", "0", "1", "1"},
	{lights, "SHADOWS", "ENABLED", "0", "0", "0", "1"},

	{rain, "VISUAL_TWEAKS", "RAIN_MAPS_QUALITY", "2", "1", "0", "0"},

	{weather, "PERFORMANCE", "SLOW_REFLECTIONS_UPDATE", "1", "1", "0", "0"},
	{weather, "PERFORMANCE", "EXTRA_CLOUDS_FIDELITY", "0", "0", "1", "1"},
	{weather, "PERFORMANCE", "ADDITIONAL_EFFECTS", "0", "1", "1", "1"},

	{general, "OPTIMIZATIONS", "AABB_TRACKS", "1", "1", "", ""},
	{general, "OPTIMIZATIONS_CPU", "FLATTEN_NODES", "1", "1", "1", ""},
	{general, "OPTIMIZATIONS_GPU", "OPTIMIZE_MESHES", "1", "1", "1", ""},
	{general, "OPTIMIZATIONS_GPU", "OPTIMIZE_MESHES_MORE", "1", "1", "1", ""},
	{dxgi, "COMMON", "MAXIMUM_LATENCY", "1", "1", "1", ""},

	{skids, "NEW_IMPLEMENTATION", "LIMIT", "20", "20", "", ""},
	{screen, "BASIC", "DISABLE_TEXTURE", "1", "", "", ""},
	{discs, "BASIC", "ENABLED", "0", "", "", ""},
	{tyres, "BASIC", "ENABLED", "0", "", "", ""},
}

// flat gilt nur auf einem einzelnen Bildschirm. In der Brille geht es nicht
// oder kostet viel zu viel.
func flat(file, sec, key string) bool {
	return file == extra || file == dxgi || file == video && sec == "POST_PROCESS" || file == mirror && key == "SKIP_FRAMES"
}

// wants rechnet aus, was für diese Wahl in den Dateien stehen soll. himmel ist
// der Himmel, der sonst gilt. kann sagt, ob der installierte Patch einen
// Schlüssel kennt.
func wants(c Wahl, m Anzeige, himmel string, kann func(file, sec, key string) bool, k karte) (out []wert) {
	vr := m.Mode == "OCULUS" || m.Mode == "OPENVR"
	set := func(file, sec string, kv ...string) {
		for i := 0; i+1 < len(kv); i += 2 {
			w := wert{file, sec, kv[i], kv[i+1]}
			if at := slices.IndexFunc(out, func(x wert) bool { return x.file == file && x.sec == sec && x.key == w.key }); at >= 0 {
				out[at] = w
			} else {
				out = append(out, w)
			}
		}
	}
	if n := slices.IndexFunc(Stufen, func(s Stufe) bool { return s.ID == c.Stufe }); n >= 0 {
		for _, t := range tafel {
			if v := t[3+n]; v != "" && !(vr && flat(t[0], t[1], t[2])) && !(m.Mode == "TRIPLE" && t[0] == extra) {
				if sec := t[1] + "2"; t[1] == "COLOR_BUFFER" && kann(t[0], sec, t[2]) { // heißt seit 0.3 so
					set(t[0], sec, t[2], v)
				} else {
					set(t[0], t[1], t[2], v)
				}
			}
		}
	}
	sparen := c.Stufe == "sparsam" || c.Stufe == "schnell"
	if c.FSR > 0 {
		q := strconv.FormatFloat(float64(c.FSR)/100, 'f', -1, 64)
		// Mit RTX-Karte und Extra FX rechnet DLSS sichtbar sauberer hoch als FSR.
		if !sparen && c.Stufe != "" && k.rtx > 0 && m.Mode == "DEFAULT" && kann(adjust, "FSR", "QUALITY_DLSS") {
			set(adjust, "FSR", "ACTIVE", "1", "OLD_IMPLEMENTATION", "3", "QUALITY_DLSS", q)
		} else if sparen && kann(adjust, "FSR", "QUALITY_SGSR1") { // seit 0.3: ein Durchgang statt zwei
			set(adjust, "FSR", "ACTIVE", "1", "OLD_IMPLEMENTATION", "8", "QUALITY_SGSR1", q, "SHARPEN_SGSR1", "0.6")
		} else {
			set(adjust, "FSR", "ACTIVE", "1", "OLD_IMPLEMENTATION", "0", "QUALITY2", q, "SHARPEN2", "0.6")
		}
	} else if c.FSR == 0 {
		set(adjust, "FSR", "ACTIVE", "0")
	}
	if c.DLSS && k.rtx == 50 && k.neural != "" && m.Mode == "DEFAULT" && kann(adjust, "NEURAL_RENDERING", "DLSS_NR_DLL") {
		set(adjust, "NEURAL_RENDERING", "ACTIVE", "4", "DLSS_NR_DLL", k.neural)
		set(extra, "BASIC", "ENABLED", "1") // liefert die Bewegungsdaten
		set(video, "POST_PROCESS", "ENABLED", "1")
	}
	if c.FPS > 0 {
		set(video, "VIDEO", "FPS_CAP_MS", strconv.FormatFloat(1000/float64(c.FPS), 'f', -1, 64))
	} else if c.FPS == 0 {
		set(video, "VIDEO", "FPS_CAP_MS", "0")
	}
	if c.Himmel != "" {
		set(weather, "BASIC", "ENABLED", "1", "IMPLEMENTATION", c.Himmel)
		himmel = c.Himmel
	}
	if himmel == "" || himmel == "base" || himmel == HimmelID {
		stil := stilOrdner + cmp.Or(himmel, "base") + stilEnde
		if c.Himmel == HimmelID { // die Wolken rechnen mit echtem Licht, das gibt es nur mit Nachbearbeitung
			set(stil, "LINEAR_COLOR_SPACE", "ENABLED", "1")
			if !vr {
				set(video, "POST_PROCESS", "ENABLED", "1")
			}
			if kann(stil, "EXTRA_EFFECTS", "FOG_VOLUMETRIC") && c.Stufe != "" {
				set(stil, "EXTRA_EFFECTS", "FOG_VOLUMETRIC", map[bool]string{true: "1", false: "0"}[c.Stufe == "foto"])
			}
		}
		if c.Stufe != "" && kann(stil, "POSTPROCESSING", "LIGHTWEIGHT_REPLACEMENT") { // entlastet Prozessor und Grafikkarte
			set(stil, "POSTPROCESSING", "LIGHTWEIGHT_REPLACEMENT", map[bool]string{true: "1", false: "0"}[sparen])
		}
	}
	if c.Filter != "" {
		if !vr {
			set(video, "POST_PROCESS", "ENABLED", "1")
		}
		set(video, "POST_PROCESS", "FILTER", c.Filter)
	}
	if findLook(c.Look) != nil {
		set(adjust, "SCRIPTABLE_FILTER", "ENABLED", "1", "ENABLED_MAIN", "1", "ENABLED_TRACK", "1", "ENABLED_REPLAYS", "1", "ENABLED_PAUSE", "1", "ENABLED_PITS", "1", "IMPLEMENTATION", FilterID)
	}
	if c.Kamera.Hinten && kann(jagd, "BASIC", "IMPLEMENTATION") {
		set(jagd, "BASIC", "ENABLED", "1", "IMPLEMENTATION", FilterID)
	}
	if c.Kamera.Kopf && !vr && kann(nacken, "SCRIPT", "IMPLEMENTATION") {
		set(nacken, "BASIC", "ENABLED", "1")
		set(nacken, "SCRIPT", "ENABLED", "1", "IMPLEMENTATION", FilterID)
	}
	if c.eigeneKamera(m.Mode) { // die verwischt selbst, doppelt wäre Matsch
		set(video, "EFFECTS", "MOTION_BLUR", "0")
		set(extra, "MOTION_BLUR", "ENABLED", "0")
	} else if (c.Look == "abend" || c.Look == "echt" || c.Look == Brutal) && !vr { // die Straße verwischt bei Tempo
		switch c.Stufe {
		case "sparsam": // kostet dort zu viel
		case "foto": // hat schon die bessere Unschärfe des Shaders Patch
			set(extra, "MOTION_BLUR", "MULT", "0.7")
		default:
			set(video, "EFFECTS", "MOTION_BLUR", "6")
		}
	}
	if !vr && (c.FSR > 0 || findLook(c.Look) != nil) { // beides greift erst nach der Nachbearbeitung
		set(video, "POST_PROCESS", "ENABLED", "1", "FXAA", "1")
	}
	return out
}
