package cli

import (
	"bytes"
	"testing"
)

func TestSetColorsAtomicOnError(t *testing.T) {
	orig := [8][]byte{
		nullColor, falseColor, trueColor, numberColor,
		stringColor, objectKeyColor, arrayColor, objectColor,
	}
	defer func() {
		nullColor, falseColor, trueColor, numberColor,
			stringColor, objectKeyColor, arrayColor, objectColor =
			orig[0], orig[1], orig[2], orig[3],
			orig[4], orig[5], orig[6], orig[7]
	}()

	err := setColors("30:invalid")
	if err == nil {
		t.Fatal("expected error for invalid color, got nil")
	}
	if got, expected := err.Error(), `invalid color: "invalid"`; got != expected {
		t.Errorf("got error %q, expected %q", got, expected)
	}

	got := [8][]byte{
		nullColor, falseColor, trueColor, numberColor,
		stringColor, objectKeyColor, arrayColor, objectColor,
	}
	for i := range orig {
		if !bytes.Equal(got[i], orig[i]) {
			t.Errorf("color[%d] mutated on error: got %q, expected %q", i, got[i], orig[i])
		}
	}

	if err := setColors("31:32::34"); err != nil {
		t.Fatalf("unexpected error for valid colors: %v", err)
	}
	expected := [8][]byte{
		newColor("31"), newColor("32"), nil, newColor("34"),
		nil, nil, nil, nil,
	}
	got = [8][]byte{
		nullColor, falseColor, trueColor, numberColor,
		stringColor, objectKeyColor, arrayColor, objectColor,
	}
	for i := range expected {
		if !bytes.Equal(got[i], expected[i]) {
			t.Errorf("color[%d] mismatch: got %q, expected %q", i, got[i], expected[i])
		}
	}
}
