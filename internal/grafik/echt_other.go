//go:build !windows

package grafik

// Außerhalb von Windows läuft kein Spiel, das die Datei laden könnte.
func signaturPasst(string) bool { return true }
