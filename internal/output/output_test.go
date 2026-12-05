package output

import "testing"

func TestSparkline(t *testing.T) {
	if got := Sparkline(nil); got != "" {
		t.Errorf("empty series = %q, want empty", got)
	}
	if got := Sparkline([]int{3, 3, 3}); got != "▁▁▁" {
		t.Errorf("flat series = %q", got)
	}
	got := Sparkline([]int{0, 5, 10})
	runes := []rune(got)
	if len(runes) != 3 {
		t.Fatalf("len = %d", len(runes))
	}
	if runes[0] != '▁' || runes[2] != '█' {
		t.Errorf("ramp = %q, want low..high", got)
	}
}
