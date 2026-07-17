package ntfsattr

import "testing"

func TestEncodeDecode(t *testing.T) {
	raw := Encode(true, true, false, true)
	if raw != (Hidden | System | Archive) {
		t.Fatalf("raw=0x%X", raw)
	}
	a := Decode(raw)
	if !a.Hidden || !a.System || !a.Archive || a.ReadOnly {
		t.Fatalf("decoded: %+v", a)
	}
	if a.String() == "" {
		t.Fatal("empty string")
	}
}

func TestEncodeEmptyIsNormal(t *testing.T) {
	if Encode(false, false, false, false) != Normal {
		t.Fatal("expected Normal")
	}
}
