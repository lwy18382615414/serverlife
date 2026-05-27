package auth

import (
	"testing"
	"time"
)

func TestLoginThrottleLocksAfterFailures(t *testing.T) {
	t.Parallel()
	current := time.Unix(1_700_000_000, 0)
	throttle := NewLoginThrottle(LoginThrottleConfig{
		Window:       10 * time.Minute,
		MaxFailures:  3,
		LockDuration: 5 * time.Minute,
		Now:          func() time.Time { return current },
	})
	key := "ip:1.2.3.4"
	for i := 0; i < 2; i++ {
		throttle.RegisterFailure(key)
		if allowed, _ := throttle.Allow(key); !allowed {
			t.Fatalf("locked too early at failure %d", i+1)
		}
	}
	throttle.RegisterFailure(key)
	allowed, retry := throttle.Allow(key)
	if allowed {
		t.Fatal("expected to be locked after 3 failures")
	}
	if retry <= 0 {
		t.Fatalf("retry-after should be positive, got %v", retry)
	}
	// 时钟前进过了锁定时长 + 触发新窗口起点。
	current = current.Add(10 * time.Minute)
	if allowed, _ := throttle.Allow(key); !allowed {
		t.Fatal("should be unlocked after lock expires")
	}
}

func TestLoginThrottleResetsOnSuccess(t *testing.T) {
	t.Parallel()
	current := time.Unix(1_700_000_000, 0)
	throttle := NewLoginThrottle(LoginThrottleConfig{
		Window:       10 * time.Minute,
		MaxFailures:  3,
		LockDuration: 5 * time.Minute,
		Now:          func() time.Time { return current },
	})
	key := "host:server:22:root"
	throttle.RegisterFailure(key)
	throttle.RegisterFailure(key)
	throttle.RegisterSuccess(key)
	for i := 0; i < 2; i++ {
		throttle.RegisterFailure(key)
	}
	if allowed, _ := throttle.Allow(key); !allowed {
		t.Fatal("Allow should remain true after success reset and only 2 failures")
	}
}

func TestLoginThrottleEmptyKeyAlwaysAllowed(t *testing.T) {
	t.Parallel()
	throttle := NewLoginThrottle(LoginThrottleConfig{})
	if allowed, _ := throttle.Allow(""); !allowed {
		t.Fatal("empty key should always be allowed")
	}
	throttle.RegisterFailure("")
	if allowed, _ := throttle.Allow(""); !allowed {
		t.Fatal("empty key should remain allowed after failures")
	}
}
