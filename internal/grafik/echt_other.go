//go:build !windows

package grafik

// Außerhalb von Windows läuft kein Spiel, das die Datei laden könnte.
func unversehrt(string) bool { return true }
