package app

import "testing"

// Die eigene Regenstärke zählt nur, wenn das Wetter überhaupt Regen bringt.
func TestRainOnlyWhenItRains(t *testing.T) {
	for _, x := range []struct {
		weather    string
		want, show int
	}{{"Clear", 80, 0}, {"Rain", 0, 60}, {"Rain", 80, 80}, {"LightRain", 0, 30}, {"Snow", 50, 0}} {
		if got := rainAt(x.weather, x.want); got != x.show {
			t.Errorf("%s mit %d: %d statt %d", x.weather, x.want, got, x.show)
		}
	}
	if got := rainCmd(50); got != "setrain 0.50 0.50 0.20" {
		t.Error(got)
	}
}
