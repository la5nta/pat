package app

import "testing"

func TestBand(t *testing.T) {
	tests := []struct {
		freq Frequency
		want string
	}{
		{3585000, "80m"},
		{14100000, "20m"},
		{18100000, "17m"},
		{145050000, "2m"},
		{433000000, "70cm"},
		{1000000, ""},
		{100000000, ""},
	}
	for _, tt := range tests {
		if got := tt.freq.Band(); got != tt.want {
			t.Errorf("Band(%d) = %q, want %q", tt.freq, got, tt.want)
		}
	}
}

func TestRMSBandConsistentWithIsBand(t *testing.T) {
	for _, f := range []Frequency{3585000, 14100000, 145050000, 433000000} {
		label := f.Band()
		if label == "" {
			t.Fatalf("Band(%d) is empty", f)
		}
		rms := RMS{Freq: f}
		if !rms.IsBand(label) {
			t.Errorf("RMS.IsBand(%q) is false for %d", label, f)
		}
	}
}
