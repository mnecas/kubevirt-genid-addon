package hook

import (
	"strings"
	"testing"
)

func TestSetGenID(t *testing.T) {
	const id = "43dc0cf8-809b-4adb-9bea-a9abb5f3d90e"
	base := []byte(`<domain type="kvm">
  <uuid>11111111-1111-1111-1111-111111111111</uuid>
</domain>`)

	out, err := SetGenID(base, id)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "<genid>"+id+"</genid>") {
		t.Fatalf("genid not inserted: %s", out)
	}

	replaced, err := SetGenID(out, "22222222-2222-2222-2222-222222222222")
	if err != nil {
		t.Fatal(err)
	}
	got := string(replaced)
	if strings.Contains(got, id) || !strings.Contains(got, "22222222-2222-2222-2222-222222222222") {
		t.Fatalf("genid not replaced: %s", got)
	}
}
