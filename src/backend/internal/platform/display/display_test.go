package display

import "testing"

func TestParseGeometries(t *testing.T) {
	output := `Screen 0: minimum 16 x 16, current 5120 x 1440, maximum 32767 x 32767
DP-1 connected 2560x1440+0+0 (normal left inverted right x axis y axis) 590mm x 340mm
   2560x1440    164.83*+
DP-2 connected primary 2560x1440+2560+0 (normal left inverted right x axis y axis) 600mm x 340mm
HDMI-A-1 disconnected (normal left inverted right x axis y axis)
DP-3 connected (normal left inverted right x axis y axis)
`
	got := parseGeometries(output)
	want := []Geometry{
		{Name: "DP-1", X: 0, Y: 0, Width: 2560, Height: 1440},
		{Name: "DP-2", X: 2560, Y: 0, Width: 2560, Height: 1440},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d geometries, want %d: %+v", len(got), len(want), got)
	}
	for index := range want {
		if got[index] != want[index] {
			t.Errorf("geometry %d = %+v, want %+v", index, got[index], want[index])
		}
	}
}
