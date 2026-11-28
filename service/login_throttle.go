package service

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/SuperMind/supermind/common"
	"github.com/go-redis/redis/v8"
)

// Failed password sign-ins are limited per account as well as per client IP:
// the IP limit alone lets an attacker who rotates addresses keep guessing one
// account's password (OWASP ASVS 4.0.3 2.2.1). The key is the submitted
// identifier, lower-cased, whether or not an account exists, so the limit
// does not reveal which accounts exist.
var (
	LoginFailureLimit                   = 10
	LoginFailureWindowSeconds     int64 = 15 * 60
	loginFailureMemoryLimiter     common.InMemoryRateLimiter
	loginFailureMemoryLimiterOnce sync.Once
)

// LoginAttempt is one admitted password check for an identifier.
type LoginAttempt struct {
	key         string
	reservation *common.RateLimitReservation
}

func loginFailureKey(identifier string) string {
	return "loginFailure:" + strings.ToLower(strings.TrimSpace(identifier))
}

// BeginLoginAttempt admits a password check for the identifier. When the
// identifier has reached the failure limit it returns nil and the number of
// seconds the client should wait.
func BeginLoginAttempt(identifier string) (*LoginAttempt, int64) {
	key := loginFailureKey(identifier)
	if common.RedisEnabled {
		ctx := context.Background()
		failures, err := common.RDB.Get(ctx, key).Int()
		if err != nil && !errors.Is(err, redis.Nil) {
			// The per-IP limit still applies; do not lock everyone out.
			common.SysError(common.LogText("failed to read sign-in failures: %s", err.Error()))
			return &LoginAttempt{key: key}, 0
		}
		if failures < LoginFailureLimit {
			return &LoginAttempt{key: key}, 0
		}
		ttl, err := common.RDB.TTL(ctx, key).Result()
		if err != nil || ttl <= 0 {
			return nil, LoginFailureWindowSeconds
		}
		return nil, int64(ttl.Seconds()) + 1
	}
	loginFailureMemoryLimiterOnce.Do(func() {
		loginFailureMemoryLimiter.Init(time.Duration(LoginFailureWindowSeconds) * time.Second)
	})
	reservation := loginFailureMemoryLimiter.Reserve(key, LoginFailureLimit, LoginFailureWindowSeconds)
	if reservation == nil {
		return nil, LoginFailureWindowSeconds
	}
	return &LoginAttempt{key: key, reservation: reservation}, 0
}

// Finish records the outcome of the password check; only failures count.
func (a *LoginAttempt) Finish(failed bool) {
	if a.reservation != nil {
		a.reservation.Complete(failed)
		return
	}
	if !failed || !common.RedisEnabled {
		return
	}
	ctx := context.Background()
	failures, err := common.RDB.Incr(ctx, a.key).Result()
	if err != nil {
		common.SysError(common.LogText("failed to record a sign-in failure: %s", err.Error()))
		return
	}
	if failures == 1 {
		common.RDB.Expire(ctx, a.key, time.Duration(LoginFailureWindowSeconds)*time.Second)
	}
}
