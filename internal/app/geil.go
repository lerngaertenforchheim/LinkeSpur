package app

import (
	"context"
	"errors"
	"io"
	"net/url"
	"os"
	"strings"

	"linkespur/internal/server"
)

// Richtig gute Autos, die nicht nur im Browser zu holen sind: Der Ersteller
// selbst hat die Datei frei bei Google Drive liegen, von dort lädt sie direkt.
// Jedes hier ist einmal geladen, installiert und geprüft.
var geil = map[string]struct{ name, file string }{
	"adriaan-porsche-carrera-gt-m-g-refresh-e1b10225":             {"Porsche Carrera GT", drive("1QfM8w6gX2NwMoIgl8uXgJvmuH6cS-CYG")},
	"bz-simworks-2017-dodge-viper-gtc-tuned-m-g-refresh-7e6c1288": {"Dodge Viper GTC tuned", drive("1w1nM-uEJQAjcurqZyvpA4LG1PXH_haJE")},
	"chemflummi-2013-rwd-fenix-p20-4-lmp2-da116d3b":               {"RWD-Fenix P20-4 LMP2", drive("1rIhZCMZ7UUd00Hw4pLW-MlXGnZg1-Pae")},
	"chemflummi-2013-rwd-fenix-p30-6-lmp1-1365ed18":               {"RWD-Fenix P30-6 LMP1", drive("1cOwkKIppZ1TNfKuI8p01nB-uWPq5VrxY")},
	"chemflummi-2023-ferrari-296-gt3-7799b30c":                    {"Ferrari 296 GT3", drive("19SBFPEBMRNxZaLjLieboaxTjYHoY5ChG")},
	"chemflummi-2023-v-series-r-f1dfef64":                         {"Cadillac V-Series.R", drive("1VNYrnuIFfG3GoHiSdn2yXW4fmeAxEwcE")},
	"chemflummi-alfa-romeo-4c-safety-car-1dda0a5a":                {"Alfa Romeo 4C Safety Car", drive("1-t4GxAUDssLwdNf1Y3_q0UTUBddSEF2a")},
	"chemflummi-audi-r10-tdi":                                     {"Audi R10 TDI", drive("1egpVrye17ArhjYgohbes8QILpaaOCjkd")},
	"chemflummi-bentley-continental-gt3-5c1944ce":                 {"Bentley Continental GT3", drive("1yCLkPY3Jc3pbsyJUWz8SfF5ZHOKvVQg5")},
	"chemflummi-bmw-z4-gt3-6026eb8d":                              {"BMW Z4 GT3", drive("1yYW3tKRoncGdnJPT4qz_AUzn_n3QURNL")},
	"chemflummi-corvette-c7-gt3-r-43b55d6f":                       {"Corvette C7 GT3-R", drive("1Sf9mWjNtzvcS3ZhGqgVYPZOhM_dly_GC")},
	"chemflummi-dodge-viper-gt3-r-cd14217e":                       {"Dodge Viper GT3-R", drive("1BqITLLESu6vwYV_azMcmX9I2b5qzFAbM")},
	"chemflummi-koenigsegg-ccx":                                   {"Koenigsegg CCX", drive("1d_BbKKDjTQt-enn33I4jtKFs2CwWHfXR")},
	"chemflummi-lamborghini-gallardo-r-ex-gt3-f41777fa":           {"Lamborghini Gallardo R-EX", drive("1BGbthHrWEodiTmI-q1N1O9XQ7QGdgia-")},
	"chemflummi-nissan-gt-r-lm-nismo-1b32a68b":                    {"Nissan GT-R LM Nismo", drive("1X3ELygJ7SEmx-LiVkWlf0Cg-VYwrAZUc")},
}

// Das Schaufenster der Startseite: handverlesene Autos mit Bild, auch wenn
// Arcmite gerade nicht erreichbar ist. Ohne seite steht der Direktlink oben in
// geil. Mit seite geht die Seite des Erstellers auf, dort kosten sie nichts.
var schaufenster = []struct{ id, name, von, werte, hinweis, bild, seite string }{
	{id: "chemflummi-koenigsegg-ccx", von: "ChemFlummi", werte: "796 940 1280 395 3,2", bild: cf("koenigsegg-ccx")},
	{id: "chemflummi-2023-v-series-r-f1dfef64", von: "ChemFlummi", werte: "801 723 1055 322 -", bild: cf("cadillac-lmdh")},
	{id: "chemflummi-dodge-viper-gt3-r-cd14217e", von: "ChemFlummi", werte: "652 823 1300 295 3,2", bild: cf("viper-gt3r")},
	{id: "chemflummi-2023-ferrari-296-gt3-7799b30c", von: "ChemFlummi", werte: "579 709 1250 - -", bild: cf("ferrari-296")},
	{id: "chemflummi-lamborghini-gallardo-r-ex-gt3-f41777fa", von: "ChemFlummi", werte: "619 593 1250 280 -", bild: cf("reiter-gallardo")},
	{id: "chemflummi-corvette-c7-gt3-r-43b55d6f", von: "ChemFlummi", werte: "587 660 1265 280 -", bild: cf("corvette-c7-gt3r")},
	{id: "chemflummi-bentley-continental-gt3-5c1944ce", von: "ChemFlummi", werte: "584 691 1275 280 -", bild: cf("bentley-gt3")},
	{id: "chemflummi-nissan-gt-r-lm-nismo-1b32a68b", von: "ChemFlummi", werte: "643 894 880 340 -", bild: cf("nissan-gtr-lm")},
	{id: "chemflummi-2013-rwd-fenix-p30-6-lmp1-1365ed18", von: "ChemFlummi", werte: "663 588 875 340 2,87", bild: cf("fenix-p30-6")},
	{id: "chemflummi-2013-rwd-fenix-p20-4-lmp2-da116d3b", von: "ChemFlummi", werte: "471 532 940 320 3,0", bild: cf("fenix-p20-4")},
	{id: "chemflummi-alfa-romeo-4c-safety-car-1dda0a5a", von: "ChemFlummi", werte: "293 431 925 245 4,5", bild: cf("alfa-4c-sc")},

	{id: "chemflummi-bmw-z4-gt3-6026eb8d", von: "ChemFlummi", werte: "540 531 1230 280 -", bild: cf("bmw-z4-gt3")},
	{id: "stunning-bmw-m3-e92-4a06c722", name: "BMW M3 E92", von: "Stunning", werte: "420 400 1580 250 4,8", bild: "831dcf54f79d1c7bb2dce9207cbb926f0b43bc2b6dfecb02359ba06a4a2e4e8b.webp", seite: "https://stunningac.gumroad.com/l/bmwrelease"},
	{id: "igna-bmw-m3-e46-n-spec-9d1f4f19", name: "BMW M3 E46 N-Spec", von: "Igna", werte: "343 365 1495 250 5,2", hinweis: "Werte vom Serien-M3. Der Mod ist getunt.", bild: "fded811dbfcb67161f86abee2c5ae881c225970e7e9a56a1e0bf0a4fe9c95279.webp", seite: "https://igna15workshop.gumroad.com/l/m3e46"},
	{id: "opperslang-bmw-m3-e36-slang-spec-fcfed0ce", name: "BMW M3 E36 Slang Spec", von: "Opperslang", werte: "321 350 1460 250 5,5", bild: "55fc8a126de3fffbfae4dbd03a902056ffa3c1e741e8e3551ff70e233ffcc7bf.webp", seite: "https://opperslang.gumroad.com/l/m3e36"},
	{id: "gmp-bmw-m5-e60-affinity-dc03c483", name: "BMW M5 E60 Pack", von: "GMP", werte: "507 520 1830 250 4,7", hinweis: "Werte vom Serien-M5, das Pack hat mehrere Fassungen.", bild: "1e785fbd636e2fc416802f6c479606b4c615b227005f88e762edd4e8874d227a.webp", seite: "https://remcojza80.gumroad.com/l/GMP-E60PACK"},

	{id: "bz-simworks-2017-dodge-viper-gtc-tuned-m-g-refresh-7e6c1288", von: "BZ Simworks", werte: "923 1060 1395 360 3,2", bild: "7689b946f16f69e08a4a5415f36106ebdca438c93bc5671772a592bcf54032ff.webp"},
	{id: "adriaan-porsche-carrera-gt-m-g-refresh-e1b10225", von: "Adriaan", werte: "612 602 1350 330 3,9", bild: "b332bbef79b104fcb4467ed00b871863fab9129d8b89fb738a4d006d68000d14.webp"},
	{id: "chemflummi-audi-r10-tdi", von: "ChemFlummi", werte: "650 1177 925 - -", bild: cf("audi-r10")},
	{id: "yuki-s-porsche-911-991-gt3-rs-1a6e6a3e", name: "Porsche 911 (991) GT3 RS", von: "Yuki", werte: "500 460 1420 310 3,3", bild: "f2a3152e765218b9197c40ff9c551eebb9d11f48f6e625328c5bf2af6d6097ea.webp", seite: "https://yukigmail4.gumroad.com/l/qwzrvb"},
	{id: "jugee8-porsche-997-2-gt2-rs-282661f8", name: "Porsche 997.2 GT2 RS", von: "Jugee8", werte: "620 700 1370 330 3,5", bild: "831a37fb7927c76ccda34649390dc1ef77727111950789bbc5c3ab7c3bc368ce.webp", seite: "https://jugee8.gumroad.com/l/windowmaker"},
	{id: "tidy-mercedes-amg-gt-black-series-safety-car-9d9aed75", name: "Mercedes-AMG GT Black Series", von: "Tidy", werte: "730 800 1540 325 3,2", bild: "7517ec26ba57167c5622d2bfb50f6917fbf75a082e74e9d1ed9db209093ee680.webp", seite: "https://xppnb1998.gumroad.com/l/GTBS"},
	{id: "lu-tha-kien-ltk-1991-mercedes-benz-190e-2-5-16-evolution-ii-w201-d8111d6f", name: "Mercedes-Benz 190E Evo II", von: "ltk", werte: "235 245 1340 250 7,1", bild: "89b277395ae0402305a07c9501362574cfca469439c38d3786a4915d96daef9f.webp", seite: "https://ltk0712.gumroad.com/l/ac190e2w201"},
	{id: "gmp-2012-mercedes-benz-c63-amg-w204-pack-a1e5dad8", name: "Mercedes-Benz C63 AMG Pack", von: "GMP", werte: "457 600 1730 250 4,5", hinweis: "Werte vom Serien-C63, das Pack hat mehrere Fassungen.", bild: "3768ee6660dd29f6d4ad40b7231bf257c0715b17e99644b77147b6d4ababffe3.still.webp", seite: "https://remcojza80.gumroad.com/l/W204PACK"},
	{id: "opperslang-mercedes-benz-500e-w124-amg-hammer-b75dfe04", name: "Mercedes-Benz 500E AMG Hammer", von: "Opperslang", werte: "381 470 1710 250 5,4", hinweis: "Werte vom E 60 AMG, laut Ersteller die Basis.", bild: "c0ea47d07c6f951b6505a62f3da99a6318c0a649f8f7165fedaf41988fbe7403.webp", seite: "https://opperslang.gumroad.com/l/stophammertime"},
	{id: "opperslang-mercedes-amg-a45-4matic-b38b5acd", name: "Mercedes-AMG A45 4MATIC", von: "Opperslang", werte: "360 450 1555 250 4,6", bild: "6f251a1ba45a40aa4f1c4fc79b298d2f9548cc1d3112b220d2532ab65bf318b6.webp", seite: "https://opperslang.gumroad.com/l/a45amg"},
	{id: "allies-motor-house-2007-audi-r8-4-2-fsi-spyder-d3678e7d", name: "Audi R8 4.2 FSI", von: "Allies Motor House", werte: "420 430 1560 301 4,6", bild: "bfb70814e6ebc0ceea606127e9c20656c233cf3a1fd08a0c0c7f8e8e6f3c1007.webp", seite: "https://threatjpn.gumroad.com/l/peoop"},
	{id: "jugee8-volkswagen-golf-1-gti-82cb5d3f", name: "Volkswagen Golf 1 GTI", von: "Jugee8", werte: "110 140 810 182 9,0", bild: "45725b507ec1b909c9695d9dc49d9a749d9f574cb175e55a0c8726206c9fabb5.webp", seite: "https://jugee8.gumroad.com/l/tmcwv"},

	// Beim Ersteller gratis (Gumroad), ohne genannte Vorlage aus einem anderen Spiel.
	{id: "uksm-bmw-m3-g80", name: "BMW M3 G80 Competition", von: "UK Street Mods", werte: "695 910 - - -", hinweis: "Werte aus der Beschreibung des Mods.", bild: "https://public-files.gumroad.com/lplz089is0mv83mpfg2iuskxr2te", seite: "https://ukstreetmods.gumroad.com/l/omguy"},
	{id: "uksm-bmw-340i-touring", name: "BMW 340i Touring Stage 2", von: "UK Street Mods", werte: "512 692 - - -", hinweis: "Werte aus der Beschreibung des Mods.", bild: "https://public-files.gumroad.com/jygpjzhuaz4xss7q4tzwvphv79c8", seite: "https://ukstreetmods.gumroad.com/l/340i"},
	{id: "uksm-bmw-335d-touring", name: "BMW 335d Touring Stage 3", von: "UK Street Mods", werte: "494 751 - - -", hinweis: "Werte aus der Beschreibung des Mods.", bild: "https://public-files.gumroad.com/bzq4h66d79w7nwenr4ajqv99v09m", seite: "https://ukstreetmods.gumroad.com/l/335d"},
	{id: "ukcu-bmw-m140i", name: "BMW M140i", von: "UK Cut Up", werte: "340 500 1525 250 4,6", bild: "https://public-files.gumroad.com/dip0o3mw279e7s5wzu9jn8an1xm0", seite: "https://ukcu.gumroad.com/l/xymjye"},
	{id: "ukcu-bmw-x3m", name: "BMW X3 M 2022", von: "UK Cut Up", werte: "480 600 1970 250 4,2", bild: "https://public-files.gumroad.com/3soun46cmqab3blbnx28km9b2iy1", seite: "https://ukcu.gumroad.com/l/nvgfd"},
	{id: "ukcu-bmw-m2-2016", name: "BMW M2 2016", von: "UK Cut Up", werte: "370 465 1520 250 4,3", bild: "https://public-files.gumroad.com/pdxz5wu7kllmmdgksrqy5o538y3b", seite: "https://ukcu.gumroad.com/l/jtsfs"},
	{id: "v6tex-bmw-m140i-m2-front", name: "BMW M140i mit M2-Front", von: "v6tex", werte: "650 - - - -", hinweis: "Leistung am Rad laut Beschreibung.", bild: "https://public-files.gumroad.com/4sj9eniugyq0n1esw260nbx7xrnj", seite: "https://v6tex.gumroad.com/l/nybvr"},
	{id: "uksm-mercedes-amg-e63s", name: "Mercedes-AMG E63 S", von: "UK Street Mods", werte: "992 1239 - - -", hinweis: "Werte aus der Beschreibung des Mods.", bild: "https://public-files.gumroad.com/pqztzm4ls7srzwgjmau1xu792cw5", seite: "https://ukstreetmods.gumroad.com/l/ehgra"},
	{id: "uksm-mercedes-c63-w204-kompressor", name: "Mercedes C63 AMG W204 Kompressor", von: "UK Street Mods", werte: "763 759 - - -", hinweis: "Werte aus der Beschreibung des Mods.", bild: "https://public-files.gumroad.com/yre74b5raxdpsc9eflwpfar862tt", seite: "https://ukstreetmods.gumroad.com/l/sqmvc"},
	{id: "ukcu-mercedes-brabus-b800", name: "Mercedes Brabus B800 E63 S", von: "UK Cut Up", werte: "1014 1267 - - -", hinweis: "Werte aus der Beschreibung des Mods.", bild: "https://public-files.gumroad.com/kneity7ifk79zvv1543pcyhw6b0h", seite: "https://ukcu.gumroad.com/l/ewtdq"},
	{id: "ukcu-audi-rs7-c8", name: "Audi RS7 C8", von: "UK Cut Up", werte: "811 1000 - - -", hinweis: "Werte der getunten Fassung, die Serie liegt bei.", bild: "https://public-files.gumroad.com/5migt9it8ar6ibb3q94bpd6xzg50", seite: "https://ukcu.gumroad.com/l/eossh"},
	{id: "uksm-audi-rs3-limousine", name: "Audi RS3 Limousine", von: "UK Street Mods", werte: "400 480 1590 250 4,1", bild: "https://public-files.gumroad.com/kzer6gz1g4cqe6jxeldfi1lt265q", seite: "https://ukstreetmods.gumroad.com/l/nwfdd"},
	{id: "uksm-audi-s3-sportback", name: "Audi S3 Sportback 2011", von: "UK Street Mods", werte: "466 759 - - -", hinweis: "Werte aus der Beschreibung des Mods.", bild: "https://public-files.gumroad.com/urusc4cwcji0eb4ciyddx5wektmy", seite: "https://ukstreetmods.gumroad.com/l/jfikry"},
	{id: "ukcu-audi-rs3-sportback-8pa", name: "Audi RS3 Sportback 2011", von: "UK Cut Up", werte: "340 450 - - -", hinweis: "Werte aus der Beschreibung des Mods.", bild: "https://public-files.gumroad.com/c156inelmljfo9e18u8rrc4xm29g", seite: "https://ukcu.gumroad.com/l/vzymnb"},
	{id: "uksm-vw-golf-gti-2007", name: "Volkswagen Golf GTI 2007", von: "UK Street Mods", werte: "279 363 - - -", hinweis: "Werte aus der Beschreibung des Mods.", bild: "https://public-files.gumroad.com/wzpmpt3lzdv7vg6qs8p4sulns6wu", seite: "https://ukstreetmods.gumroad.com/l/qrfzr"},
	{id: "uksm-vw-golf-gti-2019", name: "Volkswagen Golf GTI 2019 Stage 3", von: "UK Street Mods", werte: "518 613 - - -", hinweis: "Werte aus der Beschreibung des Mods.", bild: "https://public-files.gumroad.com/kkdl3qg6gke48ggy6hwycv8gbngr", seite: "https://ukstreetmods.gumroad.com/l/lmezn"},
	{id: "uksm-vw-golf-r-2019", name: "Volkswagen Golf R 2019", von: "UK Street Mods", werte: "487 620 - - -", hinweis: "Werte aus der Beschreibung des Mods.", bild: "https://public-files.gumroad.com/vrezne85n70oe8kzdhyp8mq9zii3", seite: "https://ukstreetmods.gumroad.com/l/qlwhl"},
	{id: "ukcu-vw-golf-r-mk6", name: "Volkswagen Golf R Mk6", von: "UK Cut Up", werte: "270 350 1541 250 5,7", bild: "https://public-files.gumroad.com/kkptfzy4dqxj4mem74efs7y2w2we", seite: "https://ukcu.gumroad.com/l/eguim"},
}

// cf ist das Vorschaubild auf der Seite von ChemFlummi.
func cf(name string) string { return "https://chemflummi.com/assets/img/" + name + "-800.webp" }

// einheiten gehört zu den fünf Zahlen in werte.
var einheiten = [...]string{"PS", "Nm", "kg", "km/h", "s"}

func schauListe() []Ware {
	out := []Ware{}
	for _, s := range schaufenster {
		w := Ware{ID: s.id, Kind: "geil", Name: s.name, By: s.von, Specs: []string{}, Tags: []string{}, Cover: s.bild}
		if g, ok := geil[s.id]; ok {
			w.Name, w.Direct = g.name, true
		}
		for i, v := range strings.Fields(s.werte) {
			if v != "-" {
				w.Specs = append(w.Specs, v+" "+einheiten[i])
			}
		}
		switch {
		case s.hinweis != "":
			w.Note = s.hinweis
		case w.Direct:
			w.Note = "Werte aus dem Datenblatt des Mods."
		default:
			w.Note = "Werte vom Serienauto, der Mod kann abweichen."
		}
		out = append(out, w)
	}
	return out
}

// schauInfo sagt, wo ein Auto aus dem Schaufenster liegt.
func schauInfo(w Ware) (WareInfo, error) {
	v := WareInfo{Ware: w, Pics: 1, cover: w.Cover}
	if g, ok := geil[w.ID]; ok {
		v.link, v.Host = g.file, "drive.google.com"
		return v, nil
	}
	for _, s := range schaufenster {
		if u, err := url.Parse(s.seite); s.id == w.ID && err == nil && u.Host != "" {
			v.link, v.Host = s.seite, u.Hostname()
			return v, nil
		}
	}
	return v, errors.New("Diesen Mod gibt es im Katalog nicht mehr.")
}

func drive(id string) string {
	return "https://drive.usercontent.google.com/download?id=" + id + "&export=download&confirm=t"
}

// fromDrive lädt von Google Drive. Ist eine Datei dort gerade zu oft geholt
// worden, kommt statt ihr eine Webseite.
func fromDrive(ctx context.Context, url, to string, progress func(done, total int64)) error {
	if err := server.Download(ctx, url, to, progress); err != nil {
		return err
	}
	f, err := os.Open(to)
	if err != nil {
		return err
	}
	defer f.Close()
	head := make([]byte, 1)
	if _, err := io.ReadFull(f, head); err != nil || head[0] == '<' {
		return errors.New("Der Download beim Ersteller ist gerade gesperrt. Versuch es später noch einmal.")
	}
	return nil
}
