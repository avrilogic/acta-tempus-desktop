//go:build windows

package secret

import "testing"

func TestRoundTrip(t *testing.T) {
	target = "ActaTempusDVR/test" // never the real key
	var s Store
	t.Cleanup(func() { _ = s.Delete() })
	if k, err := s.Get(); k != "" || err != nil {
		t.Fatalf("empty: %q, %v", k, err)
	}
	for _, want := range []string{"atk_first", "atk_second"} {
		if err := s.Set(want); err != nil {
			t.Fatal(err)
		}
		if k, err := s.Get(); k != want || err != nil {
			t.Errorf("%q, %v, want %q", k, err, want)
		}
	}
	for range 2 {
		if err := s.Delete(); err != nil {
			t.Fatal(err)
		}
	}
	if k, err := s.Get(); k != "" || err != nil {
		t.Errorf("after delete: %q, %v", k, err)
	}
}
