package auth

import (
	"sync"
	"testing"
	"time"
)

func TestSessionManagerCreateAndGet(t *testing.T) {
	t.Parallel()
	manager := NewSessionManager(SessionManagerConfig{TTL: time.Minute, SweepInterval: time.Hour})
	defer manager.Close()

	session, err := manager.CreateSession(nil, "Local Host", true, "127.0.0.1:1234")
	if err != nil {
		t.Fatalf("CreateSession() error = %v", err)
	}
	if session.Token == "" || session.CSRFToken == "" {
		t.Fatalf("token / csrf empty: %+v", session)
	}
	got, ok := manager.GetSession(session.Token)
	if !ok || got.Token != session.Token {
		t.Fatalf("GetSession() = %+v, ok=%v; want session", got, ok)
	}
}

func TestSessionManagerExpiry(t *testing.T) {
	t.Parallel()
	current := time.Date(2026, 5, 27, 0, 0, 0, 0, time.UTC)
	manager := NewSessionManager(SessionManagerConfig{
		TTL:           time.Minute,
		SweepInterval: time.Hour,
		Now:           func() time.Time { return current },
	})
	defer manager.Close()

	session, err := manager.CreateSession(nil, "Local Host", true, "127.0.0.1:1234")
	if err != nil {
		t.Fatalf("CreateSession() error = %v", err)
	}
	current = current.Add(2 * time.Minute)
	if _, ok := manager.GetSession(session.Token); ok {
		t.Fatal("expired session was returned by GetSession")
	}
}

func TestSessionManagerDestroyClosesSSH(t *testing.T) {
	t.Parallel()
	manager := NewSessionManager(SessionManagerConfig{TTL: time.Minute, SweepInterval: time.Hour})
	defer manager.Close()

	session, err := manager.CreateSession(nil, "Local Host", true, "127.0.0.1:1234")
	if err != nil {
		t.Fatalf("CreateSession() error = %v", err)
	}
	if !manager.DestroySession(session.Token) {
		t.Fatal("DestroySession returned false on existing session")
	}
	if _, ok := manager.GetSession(session.Token); ok {
		t.Fatal("destroyed session still present")
	}
	if manager.DestroySession(session.Token) {
		t.Fatal("DestroySession returned true on missing session")
	}
}

func TestSessionManagerConcurrentCreate(t *testing.T) {
	t.Parallel()
	manager := NewSessionManager(SessionManagerConfig{TTL: time.Minute, SweepInterval: time.Hour})
	defer manager.Close()

	const n = 50
	var wg sync.WaitGroup
	tokens := make(chan string, n)
	wg.Add(n)
	for i := 0; i < n; i++ {
		go func() {
			defer wg.Done()
			session, err := manager.CreateSession(nil, "Local Host", true, "127.0.0.1")
			if err != nil {
				t.Errorf("CreateSession() error = %v", err)
				return
			}
			tokens <- session.Token
		}()
	}
	wg.Wait()
	close(tokens)
	seen := map[string]bool{}
	for token := range tokens {
		if seen[token] {
			t.Fatalf("token collision: %q", token)
		}
		seen[token] = true
	}
	if len(seen) != n {
		t.Fatalf("expected %d distinct tokens, got %d", n, len(seen))
	}
}

func TestLocalAuthenticator(t *testing.T) {
	t.Parallel()
	disabled := NewLocalAuthenticator("")
	if disabled.Enabled() {
		t.Fatal("empty password should disable local mode")
	}
	if err := disabled.Verify("anything"); err != ErrLocalModeDisabled {
		t.Fatalf("Verify on disabled = %v, want ErrLocalModeDisabled", err)
	}

	enabled := NewLocalAuthenticator("hunter22-correct")
	if !enabled.Enabled() {
		t.Fatal("non-empty password should enable local mode")
	}
	if err := enabled.Verify("hunter22-correct"); err != nil {
		t.Fatalf("Verify(correct) = %v, want nil", err)
	}
	if err := enabled.Verify("hunter22-wrong"); err != ErrInvalidLocalPassword {
		t.Fatalf("Verify(wrong) = %v, want ErrInvalidLocalPassword", err)
	}
	if err := enabled.Verify(""); err != ErrInvalidLocalPassword {
		t.Fatalf("Verify(empty) = %v, want ErrInvalidLocalPassword", err)
	}
}
