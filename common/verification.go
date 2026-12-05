package common

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"strings"
	"sync"
	"time"
)

type verificationValue struct {
	code     string
	time     time.Time
	failures int
}

const (
	EmailVerificationPurpose = "v"
	PasswordResetPurpose     = "r"
	// EmailVerificationCodeDigits keeps the emailed code typable; together
	// with VerificationCodeMaxFailures and the expiry it cannot be guessed.
	EmailVerificationCodeDigits = 8
	// VerificationCodeMaxFailures wrong codes invalidate a stored email
	// verification code. Password reset tokens carry 256 random bits and are
	// not invalidated by wrong guesses, which would let anyone who knows the
	// address void its owner's reset link.
	VerificationCodeMaxFailures = 5
)

var verificationMutex sync.Mutex
var verificationMap map[string]verificationValue
var verificationMapMaxSize = 10
var VerificationValidMinutes = 10

// GenerateVerificationCode returns length random hexadecimal characters from
// a CSPRNG, or 64 (256 bits) when length is 0.
func GenerateVerificationCode(length int) string {
	if length == 0 {
		length = 64
	}
	random := make([]byte, (length+1)/2)
	_, _ = rand.Read(random) // crypto/rand.Read never returns an error
	return hex.EncodeToString(random)[:length]
}

// GenerateNumericVerificationCode returns digits uniformly random decimal
// digits from a CSPRNG.
func GenerateNumericVerificationCode(digits int) string {
	var code strings.Builder
	random := make([]byte, digits)
	for code.Len() < digits {
		_, _ = rand.Read(random) // crypto/rand.Read never returns an error
		for _, value := range random {
			// Reject 250-255 so every digit is equally likely.
			if value < 250 && code.Len() < digits {
				code.WriteByte('0' + value%10)
			}
		}
	}
	return code.String()
}

// With Redis enabled, codes live in Redis so that every gateway instance sees
// the code another one emailed. Redis keeps only the code's SHA-256 digest and
// expires it after VerificationValidMinutes; the scripts below apply the same
// single-use and failure-count rules as the in-memory map, atomically.
const verificationRegisterScript = `
redis.call('DEL', KEYS[1])
redis.call('HSET', KEYS[1], 'digest', ARGV[1], 'failures', 0)
redis.call('PEXPIRE', KEYS[1], ARGV[2])
return 1
`

// verificationMatchScript returns 1 for the stored code and removes it when
// ARGV[2] is 1. A mismatch counts against the code when ARGV[3], the failure
// limit, is positive, and reaching the limit removes it.
const verificationMatchScript = `
local digest = redis.call('HGET', KEYS[1], 'digest')
if not digest then
	return 0
end
if digest == ARGV[1] then
	if ARGV[2] == '1' then
		redis.call('DEL', KEYS[1])
	end
	return 1
end
local limit = tonumber(ARGV[3])
if limit > 0 and redis.call('HINCRBY', KEYS[1], 'failures', 1) >= limit then
	redis.call('DEL', KEYS[1])
end
return 0
`

func verificationRedisKey(key string, purpose string) string {
	return "verification:" + purpose + ":" + key
}

func verificationDigest(code string) string {
	digest := sha256.Sum256([]byte(code))
	return hex.EncodeToString(digest[:])
}

// RegisterVerificationCodeWithKey stores a new code for key and purpose,
// replacing any earlier code and its failure count. It fails only when Redis
// is enabled and cannot store the code; the code must not be sent then.
func RegisterVerificationCodeWithKey(key string, code string, purpose string) error {
	if RedisEnabled && RDB != nil {
		ttl := time.Duration(VerificationValidMinutes) * time.Minute
		return RDB.Eval(context.Background(), verificationRegisterScript, []string{verificationRedisKey(key, purpose)},
			verificationDigest(code), ttl.Milliseconds()).Err()
	}
	verificationMutex.Lock()
	defer verificationMutex.Unlock()
	verificationMap[purpose+key] = verificationValue{
		code: code,
		time: time.Now(),
	}
	if len(verificationMap) > verificationMapMaxSize {
		removeExpiredPairs()
	}
	return nil
}

// ConsumeVerificationCode reports whether code matches the unexpired code
// stored for key and purpose. A match removes the code, so it works once.
// Every mismatch counts against a stored email verification code, which is
// removed after VerificationCodeMaxFailures mismatches.
func ConsumeVerificationCode(key string, code string, purpose string) bool {
	return matchVerificationCode(key, code, purpose, true)
}

// CheckVerificationCode is ConsumeVerificationCode without removing a
// matching code, for a request that still has to pass other checks before it
// consumes the code. Mismatches count the same way.
func CheckVerificationCode(key string, code string, purpose string) bool {
	return matchVerificationCode(key, code, purpose, false)
}

func matchVerificationCode(key string, code string, purpose string, consume bool) bool {
	if RedisEnabled && RDB != nil {
		limit := VerificationCodeMaxFailures
		if purpose == PasswordResetPurpose {
			limit = 0
		}
		consumeArg := "0"
		if consume {
			consumeArg = "1"
		}
		matched, err := RDB.Eval(context.Background(), verificationMatchScript, []string{verificationRedisKey(key, purpose)},
			verificationDigest(code), consumeArg, limit).Int()
		if err != nil {
			SysError(LogText("failed to check verification code: %s", err.Error()))
			return false
		}
		return matched == 1
	}
	verificationMutex.Lock()
	defer verificationMutex.Unlock()
	value, okay := verificationMap[purpose+key]
	if !okay {
		return false
	}
	if int(time.Since(value.time).Seconds()) >= VerificationValidMinutes*60 {
		delete(verificationMap, purpose+key)
		return false
	}
	if subtle.ConstantTimeCompare([]byte(code), []byte(value.code)) == 1 {
		if consume {
			delete(verificationMap, purpose+key)
		}
		return true
	}
	if purpose == PasswordResetPurpose {
		return false
	}
	value.failures++
	if value.failures >= VerificationCodeMaxFailures {
		delete(verificationMap, purpose+key)
		return false
	}
	verificationMap[purpose+key] = value
	return false
}

// no lock inside, so the caller must lock the verificationMap before calling!
func removeExpiredPairs() {
	now := time.Now()
	for key := range verificationMap {
		if int(now.Sub(verificationMap[key].time).Seconds()) >= VerificationValidMinutes*60 {
			delete(verificationMap, key)
		}
	}
}

func init() {
	verificationMutex.Lock()
	defer verificationMutex.Unlock()
	verificationMap = make(map[string]verificationValue)
}
