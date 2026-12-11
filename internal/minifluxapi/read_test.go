package minifluxapi

import (
	"bytes"
	"testing"
)

func TestDecodeIcon(t *testing.T) {
	raw := []byte{0x89, 'P', 'N', 'G'}
	b64 := "iVBORw==" // base64 of the four bytes above

	tests := []struct {
		name string
		in   string
		want []byte
	}{
		{"empty", "", nil},
		{"base64", b64, raw},
		{"data url", "data:image/png;base64," + b64, raw},
	}
	for _, tt := range tests {
		got, err := decodeIcon(tt.in)
		if err != nil {
			t.Errorf("%s: %v", tt.name, err)
			continue
		}
		if !bytes.Equal(got, tt.want) {
			t.Errorf("%s = %v, want %v", tt.name, got, tt.want)
		}
	}
	if _, err := decodeIcon("not base64!!"); err == nil {
		t.Error("decodeIcon(garbage) = nil error")
	}
}
