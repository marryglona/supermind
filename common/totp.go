package common

import (
	"crypto/rand"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
)

const (
	// Backup code settings.
	BackupCodeLength = 8 // Characters per backup code.
	BackupCodeCount  = 4 // Number of backup codes to generate.

	// Lockout settings.
	MaxFailAttempts = 5   // Maximum number of failed attempts.
	LockoutDuration = 300 // Lockout duration in seconds.
)

// GenerateTOTPSecret generates a TOTP secret and configuration.
func GenerateTOTPSecret(accountName string) (*otp.Key, error) {
	issuer := Get2FAIssuer()
	return totp.Generate(totp.GenerateOpts{
		Issuer:      issuer,
		AccountName: accountName,
		Period:      30,
		Digits:      otp.DigitsSix,
		Algorithm:   otp.AlgorithmSHA1,
	})
}

// ValidateTOTPCode verifies a TOTP code.
func ValidateTOTPCode(secret, code string) bool {
	// Normalize the code.
	cleanCode := strings.ReplaceAll(code, " ", "")
	if len(cleanCode) != 6 {
		return false
	}

	// Verify the code.
	return totp.Validate(cleanCode, secret)
}

// MatchTOTPCode returns the time step whose code matches, accepting the same
// one-step clock skew as ValidateTOTPCode. Callers use the step to reject a
// code that was already consumed.
func MatchTOTPCode(secret, code string, now time.Time) (int64, bool) {
	cleanCode := strings.ReplaceAll(code, " ", "")
	if len(cleanCode) != 6 {
		return 0, false
	}
	opts := totp.ValidateOpts{Period: 30, Skew: 0, Digits: otp.DigitsSix, Algorithm: otp.AlgorithmSHA1}
	current := now.Unix() / 30
	for _, step := range []int64{current - 1, current, current + 1} {
		valid, err := totp.ValidateCustom(cleanCode, secret, time.Unix(step*30, 0), opts)
		if err == nil && valid {
			return step, true
		}
	}
	return 0, false
}

// GenerateBackupCodes generates recovery codes.
func GenerateBackupCodes() ([]string, error) {
	codes := make([]string, BackupCodeCount)

	for i := range BackupCodeCount {
		code, err := generateRandomBackupCode()
		if err != nil {
			return nil, err
		}
		codes[i] = code
	}

	return codes, nil
}

// generateRandomBackupCode generates one backup code.
func generateRandomBackupCode() (string, error) {
	const charset = "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	code := make([]byte, BackupCodeLength)

	for i := range code {
		randomBytes := make([]byte, 1)
		_, err := rand.Read(randomBytes)
		if err != nil {
			return "", err
		}
		code[i] = charset[int(randomBytes[0])%len(charset)]
	}

	// Format the code as XXXX-XXXX.
	return fmt.Sprintf("%s-%s", string(code[:4]), string(code[4:])), nil
}

// ValidateBackupCode checks the backup code format.
func ValidateBackupCode(code string) bool {
	// Remove separators and convert to uppercase.
	cleanCode := strings.ToUpper(strings.ReplaceAll(code, "-", ""))
	if len(cleanCode) != BackupCodeLength {
		return false
	}

	// Check the character set.
	for _, char := range cleanCode {
		if (char < 'A' || char > 'Z') && (char < '0' || char > '9') {
			return false
		}
	}

	return true
}

// NormalizeBackupCode normalizes the backup code format.
func NormalizeBackupCode(code string) string {
	cleanCode := strings.ToUpper(strings.ReplaceAll(code, "-", ""))
	if len(cleanCode) == BackupCodeLength {
		return fmt.Sprintf("%s-%s", cleanCode[:4], cleanCode[4:])
	}
	return code
}

// HashBackupCode hashes a backup code.
func HashBackupCode(code string) (string, error) {
	normalizedCode := NormalizeBackupCode(code)
	return Password2Hash(normalizedCode)
}

// Get2FAIssuer returns the two-factor authentication issuer name.
func Get2FAIssuer() string {
	return SystemName
}

// ValidateNumericCode checks the format of a numeric verification code.
func ValidateNumericCode(code string) (string, error) {
	// Remove spaces.
	code = strings.ReplaceAll(code, " ", "")

	if len(code) != 6 {
		return "", errors.New("the verification code must be 6 digits")
	}

	// Require digits only.
	if _, err := strconv.Atoi(code); err != nil {
		return "", errors.New("the verification code must contain only digits")
	}

	return code, nil
}

// GenerateQRCodeData generates the data for a QR code.
func GenerateQRCodeData(secret, username string) string {
	issuer := Get2FAIssuer()
	accountName := fmt.Sprintf("%s (%s)", username, issuer)
	return fmt.Sprintf("otpauth://totp/%s:%s?secret=%s&issuer=%s&digits=6&period=30",
		issuer, accountName, secret, issuer)
}
