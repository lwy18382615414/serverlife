package auth

import (
	"testing"
)

func TestBuildAuthMethodRejectsUnknownType(t *testing.T) {
	t.Parallel()
	_, err := buildAuthMethod(SSHCredential{AuthType: "magic"})
	if err == nil {
		t.Fatal("expected error for unknown auth type")
	}
}

func TestBuildAuthMethodRejectsEmptyPassword(t *testing.T) {
	t.Parallel()
	_, err := buildAuthMethod(SSHCredential{AuthType: "password", Secret: ""})
	if err == nil {
		t.Fatal("expected error for empty password")
	}
}

func TestBuildAuthMethodAcceptsPassword(t *testing.T) {
	t.Parallel()
	method, err := buildAuthMethod(SSHCredential{AuthType: "password", Secret: "x"})
	if err != nil || method == nil {
		t.Fatalf("buildAuthMethod(password) error = %v, method = %v", err, method)
	}
}

func TestBuildAuthMethodRejectsInvalidPrivateKey(t *testing.T) {
	t.Parallel()
	_, err := buildAuthMethod(SSHCredential{AuthType: "private_key", Secret: "not a pem"})
	if err == nil {
		t.Fatal("expected error for invalid PEM private key")
	}
}

func TestValidateRemoteHostInput(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		host    string
		port    int
		user    string
		wantErr bool
	}{
		{"ok", "1.2.3.4", 22, "root", false},
		{"trim", "  1.2.3.4  ", 22, "  root  ", false},
		{"empty host", "", 22, "root", true},
		{"empty user", "1.2.3.4", 22, "", true},
		{"bad port", "1.2.3.4", -1, "root", true},
		{"newline injection", "1.2.3.4\nbad", 22, "root", true},
	}
	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, _, _, err := ValidateRemoteHostInput(tc.host, tc.port, tc.user)
			if (err != nil) != tc.wantErr {
				t.Fatalf("ValidateRemoteHostInput err = %v, wantErr = %v", err, tc.wantErr)
			}
		})
	}
}
