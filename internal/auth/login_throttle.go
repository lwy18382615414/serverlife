package auth

import (
	"sync"
	"time"
)

// LoginThrottleConfig 配置登录滥用防护。
type LoginThrottleConfig struct {
	// Window 是滑动窗口长度，<=0 时使用 10 分钟。
	Window time.Duration
	// MaxFailures 是单维度允许的最大失败次数，<=0 时使用 5。
	MaxFailures int
	// LockDuration 是锁定时长，<=0 时使用 15 分钟。
	LockDuration time.Duration
	// Now 用于测试注入时钟。
	Now func() time.Time
}

// LoginThrottle 实现按"源 IP"与"host:port:username"双维度的失败计数与指数退避。
//
// 调用契约：
//   - Allow(key) 在进入登录逻辑前调用，返回 false 时拒绝该次尝试。
//   - RegisterFailure(key) 在登录失败（凭证错误、TOFU 拒绝、host key 不匹配等）时调用。
//   - RegisterSuccess(key) 在登录成功时调用，清零计数并解除锁定。
//
// 多个 key（如 "ip:1.2.3.4" 与 "host:10.0.0.1:22:root"）应分别调用 Allow / Register*，
// 任一维度被锁定即拒绝登录。
type LoginThrottle struct {
	mu           sync.Mutex
	buckets      map[string]*throttleBucket
	window       time.Duration
	maxFailures  int
	lockDuration time.Duration
	now          func() time.Time
}

type throttleBucket struct {
	failures   int
	firstFail  time.Time
	lockedTill time.Time
}

// NewLoginThrottle 创建一个登录限流器。
func NewLoginThrottle(config LoginThrottleConfig) *LoginThrottle {
	window := config.Window
	if window <= 0 {
		window = 10 * time.Minute
	}
	maxFailures := config.MaxFailures
	if maxFailures <= 0 {
		maxFailures = 5
	}
	lockDuration := config.LockDuration
	if lockDuration <= 0 {
		lockDuration = 15 * time.Minute
	}
	now := config.Now
	if now == nil {
		now = time.Now
	}
	return &LoginThrottle{
		buckets:      make(map[string]*throttleBucket),
		window:       window,
		maxFailures:  maxFailures,
		lockDuration: lockDuration,
		now:          now,
	}
}

// Allow 判断该 key 是否允许尝试登录；返回 false 时 retryAfter 为建议的下一次尝试间隔。
func (t *LoginThrottle) Allow(key string) (allowed bool, retryAfter time.Duration) {
	if key == "" {
		return true, 0
	}
	now := t.now()
	t.mu.Lock()
	defer t.mu.Unlock()
	bucket, ok := t.buckets[key]
	if !ok {
		return true, 0
	}
	if now.Before(bucket.lockedTill) {
		return false, bucket.lockedTill.Sub(now)
	}
	// 锁过期后清理状态。
	if !bucket.lockedTill.IsZero() && !now.Before(bucket.lockedTill) {
		delete(t.buckets, key)
	}
	return true, 0
}

// RegisterFailure 累加该 key 的失败次数，必要时锁定。
func (t *LoginThrottle) RegisterFailure(key string) {
	if key == "" {
		return
	}
	now := t.now()
	t.mu.Lock()
	defer t.mu.Unlock()
	bucket, ok := t.buckets[key]
	if !ok {
		bucket = &throttleBucket{}
		t.buckets[key] = bucket
	}
	if !bucket.lockedTill.IsZero() && now.Before(bucket.lockedTill) {
		// 已锁定期间继续失败：延长锁定时长，做指数退避。
		bucket.lockedTill = now.Add(t.lockDuration * 2)
		return
	}
	if bucket.firstFail.IsZero() || now.Sub(bucket.firstFail) > t.window {
		bucket.failures = 0
		bucket.firstFail = now
	}
	bucket.failures++
	if bucket.failures >= t.maxFailures {
		bucket.lockedTill = now.Add(t.lockDuration)
	}
}

// RegisterSuccess 在登录成功后清零该 key 的状态。
func (t *LoginThrottle) RegisterSuccess(key string) {
	if key == "" {
		return
	}
	t.mu.Lock()
	delete(t.buckets, key)
	t.mu.Unlock()
}

// SnapshotLocked 仅用于测试与诊断：返回当前仍在锁定中的 key 数量。
func (t *LoginThrottle) SnapshotLocked() int {
	now := t.now()
	t.mu.Lock()
	defer t.mu.Unlock()
	count := 0
	for _, bucket := range t.buckets {
		if !bucket.lockedTill.IsZero() && now.Before(bucket.lockedTill) {
			count++
		}
	}
	return count
}
