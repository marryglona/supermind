package common

import (
	"crypto/rand"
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

// RegisterVerificationCodeWithKey stores a new code for key and purpose,
// replacing any earlier code and its failure count.
func RegisterVerificationCodeWithKey(key string, code string, purpose string) {
	verificationMutex.Lock()
	defer verificationMutex.Unlock()
	verificationMap[purpose+key] = verificationValue{
		code: code,
		time: time.Now(),
	}
	if len(verificationMap) > verificationMapMaxSize {
		removeExpiredPairs()
	}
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
