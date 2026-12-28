Kopie von github.com/nwaples/rardecode/v2 v2.4.6 (BSD-Lizenz, siehe LICENSE) mit einer Korrektur in `decode_reader.go`:

Wird das Fenster nachgeladen, während `bufBytes` schon einen Teil eines Filterblocks gelesen hat, rechnete `queueFilter` die Position neuer Filter ohne diesen Teil. Folge: „invalid filter“ oder falsche Prüfsumme bei vielen RAR4-Archiven. Das Feld `held` zählt den Teil jetzt mit. Geprüft mit 18 echten Mod-Archiven gegen UnRAR: vorher 6 defekt, jetzt alle gleich.
