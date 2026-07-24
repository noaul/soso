package main

import "testing"

func TestValidateListenRequiresAuthenticationOutsideLoopback(t *testing.T) {
	if err := validateListen("127.0.0.1:8090", "", ""); err != nil {
		t.Fatalf("loopback should be allowed: %v", err)
	}
	if err := validateListen("0.0.0.0:8090", "", ""); err == nil {
		t.Fatal("public listen without authentication should be rejected")
	}
	if err := validateListen("0.0.0.0:8090", "admin", "secret"); err != nil {
		t.Fatalf("authenticated public listen should be allowed: %v", err)
	}
}
