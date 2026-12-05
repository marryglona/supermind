package service

import (
	"context"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/SuperMind/supermind/common"
)

// Failed password sign-ins are limited per account as well as per client IP:
// the IP limit alone lets an attacker who rotates addresses keep guessing one
// account's password (OWASP ASVS 5.0 6.3.1). The key is the resolved account,
// so a username, its email and any spelling the database collation matches
// share one counter. Identifiers that name no account get their own counter,
// which bounds password spraying against them without revealing that the
// account is missing: both kinds are refused the same way.
//
// A check is reserved before the password is compared, so concurrent guesses
// cannot all pass the limit before any of them is recorded as a failure.
var (
	LoginFailureLimit                   = 10
	LoginFailureWindowSeconds     int64 = 15 * 60
	loginFailureMemoryLimiter     common.InMemoryRateLimiter
	loginFailureMemoryLimiterOnce sync.Once
)

// loginReserveScript counts the attempt before it runs. The window starts at
// the first counted attempt. A refused attempt is not counted and returns the
// seconds until the window ends; an admitted one returns 0.
const loginReserveScript = `
local count = redis.call('INCR', KEYS[1])
if redis.call('TTL', KEYS[1]) < 0 then
	redis.call('EXPIRE', KEYS[1], ARGV[2])
end
if count <= tonumber(ARGV[1]) then
	return 0
end
redis.call('DECR', KEYS[1])
return math.max(redis.call('TTL', KEYS[1]), 1)
`

// loginReleaseScript uncounts an admitted attempt whose password was right.
const loginReleaseScript = `
local count = tonumber(redis.call('GET', KEYS[1]) or '0')
if count > 0 then
	redis.call('DECR', KEYS[1])
end
return 0
`

// LoginAttempt is one admitted password check for an account or identifier.
type LoginAttempt struct {
	key         string
	reservation *common.RateLimitReservation
	once        sync.Once
}

func loginFailureKey(userID int, identifier string) string {
	if userID > 0 {
		return "loginFailure:user:" + strconv.Itoa(userID)
	}
	return "loginFailure:name:" + strings.ToLower(strings.TrimSpace(identifier))
}

// BeginLoginAttempt reserves a password check for the account userID, or for
// the submitted identifier when it names no account (userID 0). When the
// limit is reached it returns nil and the number of seconds the client should
// wait. Every admitted attempt must be finished.
func BeginLoginAttempt(userID int, identifier string) (*LoginAttempt, int64) {
	key := loginFailureKey(userID, identifier)
	if common.RedisEnabled {
		retryAfter, err := common.RDB.Eval(context.Background(), loginReserveScript, []string{key}, LoginFailureLimit, LoginFailureWindowSeconds).Int64()
		if err != nil {
			// The per-IP limit still applies; do not lock everyone out.
			common.SysError(common.LogText("failed to reserve a sign-in attempt: %s", err.Error()))
			return &LoginAttempt{}, 0
		}
		if retryAfter > 0 {
			return nil, retryAfter
		}
		return &LoginAttempt{key: key}, 0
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
	a.once.Do(func() {
		if a.reservation != nil {
			a.reservation.Complete(failed)
			return
		}
		if failed || a.key == "" {
			return
		}
		if err := common.RDB.Eval(context.Background(), loginReleaseScript, []string{a.key}).Err(); err != nil {
			common.SysError(common.LogText("failed to release a sign-in attempt: %s", err.Error()))
		}
	})
}
