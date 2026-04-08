package signing

import "testing"

func TestHMACSHA256Header(t *testing.T) {
	t.Parallel()

	got := HMACSHA256Header("topsecret", []byte(`{"hello":"world"}`))
	want := "sha256=afd00617ceb8f63e65ea5c310f06bf78c3901e7a713db532e25da26ad63c7236"

	if got != want {
		t.Fatalf("expected %s, got %s", want, got)
	}
}
