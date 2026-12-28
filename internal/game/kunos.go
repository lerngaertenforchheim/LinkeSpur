package game

import "strings"

// Originalinhalte des Spiels. Die hat jeder Mitspieler selbst (oder als DLC
// gekauft), darum bietet der Launcher sie nie zum Download an.
var kunosCars = set(`abarth500 abarth500_s1 alfa_romeo_giulietta_qv alfa_romeo_giulietta_qv_le bmw_1m bmw_1m_s3
bmw_m3_e30 bmw_m3_e30_drift bmw_m3_e30_dtm bmw_m3_e30_gra bmw_m3_e30_s1 bmw_m3_e92 bmw_m3_e92_drift bmw_m3_e92_s1
bmw_m3_gt2 bmw_z4 bmw_z4_drift bmw_z4_gt3 bmw_z4_s1 ferrari_312t ferrari_458 ferrari_458_gt2 ferrari_458_s3
ferrari_599xxevo ferrari_f40 ferrari_f40_s3 ferrari_laferrari ktm_xbow_r lotus_2_eleven lotus_2_eleven_gt4 lotus_49
lotus_98t lotus_elise_sc lotus_elise_sc_s1 lotus_elise_sc_s2 lotus_evora_gtc lotus_evora_gte lotus_evora_gte_carbon
lotus_evora_gx lotus_evora_s lotus_evora_s_s2 lotus_exige_240 lotus_exige_240_s3 lotus_exige_s lotus_exige_s_roadster
lotus_exige_scura lotus_exige_v6_cup lotus_exos_125 lotus_exos_125_s1 mclaren_mp412c mclaren_mp412c_gt3 mercedes_sls
mercedes_sls_gt3 p4-5_2011 pagani_huayra pagani_zonda_r shelby_cobra_427sc tatuusfa1 ruf_yellowbird`)

var kunosTracks = set(`drag1000 drag2000 drag200 drag500 drift imola magione monza monza66 mugello spa trento-bondone`)

func set(s string) map[string]bool {
	m := map[string]bool{}
	for _, f := range strings.Fields(s) {
		m[f] = true
	}
	return m
}

func IsKunosCar(id string) bool {
	id = strings.ToLower(id)
	return strings.HasPrefix(id, "ks_") || kunosCars[id]
}

func IsKunosTrack(id string) bool {
	id = strings.ToLower(id)
	return strings.HasPrefix(id, "ks_") || kunosTracks[id]
}

// Brave Straßenautos aus dem Grundspiel, falls keine Verkehrsautos installiert sind.
var StreetFallback = strings.Fields(`abarth500 ks_abarth_595ss alfa_romeo_giulietta_qv ks_alfa_mito_qv bmw_1m
ks_audi_a1s1 ks_audi_tt_vln ks_mazda_mx5_nd ks_mazda_mx5_na ks_toyota_ae86 ks_toyota_gt86 ks_ford_mustang_2015
ks_nissan_370z ks_porsche_macan ks_lamborghini_miura_sv lotus_elise_sc bmw_z4`)
