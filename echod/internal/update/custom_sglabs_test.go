package update

import "testing"

// A build of this branch takes the custom server's manifest signed over either domain, and nothing
// else: the bare bytes or another key still fail.
func TestCustomTakesTheLegacyOwnerDomainToo(t *testing.T) {
	seed, pub := testKey(t)
	other, _ := testKey(t)
	set(t, &customKey, pub)
	body := []byte(`{"version":"1.0.0"}`)
	sign := func(domain string, key string) []byte {
		s, err := Sign(append([]byte(domain), body...), key)
		if err != nil {
			t.Fatal(err)
		}
		return []byte(s)
	}
	if err := verifyCustom(body, sign(CustomDomain, seed)); err != nil {
		t.Errorf("the custom domain: %v", err)
	}
	if err := verifyCustom(body, sign(legacyOwnerDomain, seed)); err != nil {
		t.Errorf("the legacy owner domain: %v", err)
	}
	if verifyCustom(body, sign("", seed)) == nil {
		t.Error("a signature without a domain was taken")
	}
	if verifyCustom(body, sign(CustomDomain, other)) == nil {
		t.Error("another key was taken")
	}
}
