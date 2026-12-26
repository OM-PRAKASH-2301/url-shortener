package shortener

import "testing"

func TestEncode(t *testing.T) {
	tests := []struct {
		name string
		in   int64
		want string
	}{
		{"zero", 0, "0"},
		{"single digit", 9, "9"},
		{"first letter", 10, "a"},
		{"base boundary", 62, "10"},
		{"typical id", 125, "21"},
		{"large id", 1000000, "4c92"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Encode(tt.in); got != tt.want {
				t.Errorf("Encode(%d) = %q, want%q", tt.in, got, tt.want)
			}
		})
	}
}
