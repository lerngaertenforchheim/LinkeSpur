package app

import (
	"context"
	"errors"
	"io"
	"os"

	"linkespur/internal/server"
)

// Richtig gute Autos, die nicht nur im Browser zu holen sind: Der Ersteller
// selbst hat die Datei frei bei Google Drive liegen, von dort lädt sie direkt.
// Jedes hier ist einmal geladen, installiert und geprüft.
var geil = map[string]struct{ name, file string }{
	"adriaan-porsche-carrera-gt-m-g-refresh-e1b10225":   {"Porsche Carrera GT", drive("1QfM8w6gX2NwMoIgl8uXgJvmuH6cS-CYG")},
	"chemflummi-2023-ferrari-296-gt3-7799b30c":          {"Ferrari 296 GT3", drive("19SBFPEBMRNxZaLjLieboaxTjYHoY5ChG")},
	"chemflummi-bmw-z4-gt3-6026eb8d":                    {"BMW Z4 GT3", drive("1yYW3tKRoncGdnJPT4qz_AUzn_n3QURNL")},
	"chemflummi-lamborghini-gallardo-r-ex-gt3-f41777fa": {"Lamborghini Gallardo R-EX", drive("1BGbthHrWEodiTmI-q1N1O9XQ7QGdgia-")},
	"chemflummi-nissan-gt-r-lm-nismo-1b32a68b":          {"Nissan GT-R LM Nismo", drive("1X3ELygJ7SEmx-LiVkWlf0Cg-VYwrAZUc")},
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
