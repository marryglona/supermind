package common

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"slices"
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
	// PasswordResetMaxTokens unexpired reset tokens are kept per address. A
	// new reset request adds a token rather than replacing the earlier ones,
	// so a request by anyone who knows the address does not void the link its
	// owner already holds; using any of them removes them all.
	PasswordResetMaxTokens = 10
)

var verificationMutex sync.Mutex

// verificationMap holds the codes stored for a purpose and key, oldest
// first: one email verification code, or up to PasswordResetMaxTokens
// password reset tokens.
var verificationMap map[string][]verificationValue
var verificationMapMaxSize = 10
var VerificationValidMinutes = 10

// VerificationMailInterval is the least time between two verification or
// password reset mails of one purpose to one address. The public endpoints
// are otherwise limited only per client, so without it anyone who knows an
// address could flood its mailbox from several clients. A request within the
// interval is answered as usual but sends nothing.
var VerificationMailInterval = time.Minute
var verificationMailMap map[string]time.Time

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

// passwordResetRegisterScript adds the digest ARGV[1], expiring at ARGV[3]
// in Unix milliseconds, to the reset tokens of KEYS[1], a hash of digests to
// expiry times. Each token expires at least a millisecond after the one
// before, so the expiry times keep the order the tokens were added in. It
// drops the tokens expired by ARGV[2] and any field that is not a digest,
// and the oldest token when ARGV[4] are kept already. The key expires with
// its newest token.
const passwordResetRegisterScript = `
local now = tonumber(ARGV[2])
local fields = redis.call('HGETALL', KEYS[1])
local count, oldest, oldestExpiry, newestExpiry = 0, nil, nil, 0
for i = 1, #fields, 2 do
	local expiry = tonumber(fields[i + 1])
	if string.len(fields[i]) ~= 64 or not expiry or expiry <= now then
		redis.call('HDEL', KEYS[1], fields[i])
	else
		count = count + 1
		if not oldestExpiry or expiry < oldestExpiry then
			oldest, oldestExpiry = fields[i], expiry
		end
		newestExpiry = math.max(newestExpiry, expiry)
	end
end
if count >= tonumber(ARGV[4]) then
	redis.call('HDEL', KEYS[1], oldest)
end
local expiry = math.max(tonumber(ARGV[3]), newestExpiry + 1)
redis.call('HSET', KEYS[1], ARGV[1], string.format('%.0f', expiry))
redis.call('PEXPIRE', KEYS[1], string.format('%.0f', expiry - now))
return 1
`

// passwordResetMatchScript returns 1 when the digest ARGV[1] is a reset token
// of KEYS[1] that has not expired by ARGV[2], and then removes all of the
// address's tokens when ARGV[3] is 1.
const passwordResetMatchScript = `
local expiry = tonumber(redis.call('HGET', KEYS[1], ARGV[1]) or '')
if not expiry or expiry <= tonumber(ARGV[2]) then
	return 0
end
if ARGV[3] == '1' then
	redis.call('DEL', KEYS[1])
end
return 1
`

func verificationRedisKey(key string, purpose string) string {
	return "verification:" + purpose + ":" + key
}

func verificationMailRedisKey(address string, purpose string) string {
	return "verification-mail:" + purpose + ":" + address
}

func verificationDigest(code string) string {
	digest := sha256.Sum256([]byte(code))
	return hex.EncodeToString(digest[:])
}

// ReserveVerificationMail reports whether a mail of purpose may be sent to
// address now, and records it when so: at most one mail of a purpose goes to
// an address, in any letter case, within VerificationMailInterval. The caller
// answers a refused request like any other but sends nothing. It fails only
// when Redis is enabled and cannot record the mail; nothing may be sent then.
func ReserveVerificationMail(address string, purpose string) (bool, error) {
	if VerificationMailInterval <= 0 {
		return true, nil
	}
	address = strings.ToLower(strings.TrimSpace(address))
	if RedisEnabled && RDB != nil {
		return RDB.SetNX(context.Background(), verificationMailRedisKey(address, purpose), 1, VerificationMailInterval).Result()
	}
	verificationMutex.Lock()
	defer verificationMutex.Unlock()
	now := time.Now()
	if sent, ok := verificationMailMap[purpose+address]; ok && now.Sub(sent) < VerificationMailInterval {
		return false, nil
	}
	verificationMailMap[purpose+address] = now
	if len(verificationMailMap) > verificationMapMaxSize {
		for key, sent := range verificationMailMap {
			if now.Sub(sent) >= VerificationMailInterval {
				delete(verificationMailMap, key)
			}
		}
	}
	return true, nil
}

// ReleaseVerificationMail withdraws the reservation of a mail that was not
// sent, so that the address can be sent one again right away.
func ReleaseVerificationMail(address string, purpose string) {
	address = strings.ToLower(strings.TrimSpace(address))
	if RedisEnabled && RDB != nil {
		if err := RDB.Del(context.Background(), verificationMailRedisKey(address, purpose)).Err(); err != nil {
			SysError(LogText("failed to release verification mail reservation: %s", err.Error()))
		}
		return
	}
	verificationMutex.Lock()
	defer verificationMutex.Unlock()
	delete(verificationMailMap, purpose+address)
}

// RegisterVerificationCodeWithKey stores a new code for key and purpose. An
// email verification code replaces any earlier code and its failure count; a
// password reset token joins the address's unexpired tokens. It fails only
// when Redis is enabled and cannot store the code; the code must not be sent
// then.
func RegisterVerificationCodeWithKey(key string, code string, purpose string) error {
	now := time.Now()
	ttl := time.Duration(VerificationValidMinutes) * time.Minute
	if RedisEnabled && RDB != nil {
		if purpose == PasswordResetPurpose {
			return RDB.Eval(context.Background(), passwordResetRegisterScript, []string{verificationRedisKey(key, purpose)},
				verificationDigest(code), now.UnixMilli(), now.Add(ttl).UnixMilli(), PasswordResetMaxTokens).Err()
		}
		return RDB.Eval(context.Background(), verificationRegisterScript, []string{verificationRedisKey(key, purpose)},
			verificationDigest(code), ttl.Milliseconds()).Err()
	}
	verificationMutex.Lock()
	defer verificationMutex.Unlock()
	value := verificationValue{code: code, time: now}
	if purpose == PasswordResetPurpose {
		tokens := slices.DeleteFunc(verificationMap[purpose+key], verificationExpired)
		if len(tokens) >= PasswordResetMaxTokens {
			tokens = tokens[len(tokens)-PasswordResetMaxTokens+1:]
		}
		verificationMap[purpose+key] = append(tokens, value)
	} else {
		verificationMap[purpose+key] = []verificationValue{value}
	}
	if len(verificationMap) > verificationMapMaxSize {
		removeExpiredPairs()
	}
	return nil
}

// ConsumeVerificationCode reports whether code matches an unexpired code
// stored for key and purpose. A match removes the stored codes, so it works
// once. Every mismatch counts against a stored email verification code, which
// is removed after VerificationCodeMaxFailures mismatches.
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
		consumeArg := "0"
		if consume {
			consumeArg = "1"
		}
		var matched int
		var err error
		if purpose == PasswordResetPurpose {
			matched, err = RDB.Eval(context.Background(), passwordResetMatchScript, []string{verificationRedisKey(key, purpose)},
				verificationDigest(code), time.Now().UnixMilli(), consumeArg).Int()
		} else {
			matched, err = RDB.Eval(context.Background(), verificationMatchScript, []string{verificationRedisKey(key, purpose)},
				verificationDigest(code), consumeArg, VerificationCodeMaxFailures).Int()
		}
		if err != nil {
			SysError(LogText("failed to check verification code: %s", err.Error()))
			return false
		}
		return matched == 1
	}
	verificationMutex.Lock()
	defer verificationMutex.Unlock()
	values := slices.DeleteFunc(verificationMap[purpose+key], verificationExpired)
	if len(values) == 0 {
		delete(verificationMap, purpose+key)
		return false
	}
	verificationMap[purpose+key] = values
	matched := false
	for _, value := range values {
		if subtle.ConstantTimeCompare([]byte(code), []byte(value.code)) == 1 {
			matched = true
		}
	}
	if matched {
		if consume {
			delete(verificationMap, purpose+key)
		}
		return true
	}
	if purpose == PasswordResetPurpose {
		return false
	}
	values[0].failures++
	if values[0].failures >= VerificationCodeMaxFailures {
		delete(verificationMap, purpose+key)
	}
	return false
}

func verificationExpired(value verificationValue) bool {
	return int(time.Since(value.time).Seconds()) >= VerificationValidMinutes*60
}

// no lock inside, so the caller must lock the verificationMap before calling!
func removeExpiredPairs() {
	for key, values := range verificationMap {
		if values = slices.DeleteFunc(values, verificationExpired); len(values) == 0 {
			delete(verificationMap, key)
		} else {
			verificationMap[key] = values
		}
	}
}

func init() {
	verificationMutex.Lock()
	defer verificationMutex.Unlock()
	verificationMap = make(map[string][]verificationValue)
	verificationMailMap = make(map[string]time.Time)
}
