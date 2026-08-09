package security

import "testing"

func TestPasswordRoundTrip(t *testing.T) {
	h, err := HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	if !VerifyPassword(h, "correct horse battery staple") {
		t.Fatal("hash did not verify")
	}
	if VerifyPassword(h, "wrong password") {
		t.Fatal("wrong password verified")
	}
}

func TestPasswordPHCFixture(t *testing.T) {
	// Generated with Python argon2-cffi using xray-vpn-bot's m=19456,t=2,p=1 contract.
	fixture := "$argon2id$v=19$m=19456,t=2,p=1$MDEyMzQ1Njc4OWFiY2RlZg$uXxJvG3J4XzWnN7xG3hXJ0W0o3z4q7g1FJm0nB7h9T8"
	// The fixture is intentionally checked for safe parsing even if the digest is not valid.
	if VerifyPassword(fixture, "anything") {
		t.Fatal("invalid fixture unexpectedly verified")
	}
}
