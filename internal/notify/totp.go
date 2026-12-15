package notify

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" // #nosec G505 -- RFC 6238 TOTP standard uses HMAC-SHA1
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"os/exec"
	"strings"
	"time"
)

const totpPeriodSeconds = 30

// GenerateTOTPSecret returns a random 160-bit Base32 secret (no padding)
// suitable for authenticator apps (Google Authenticator, 1Password, Authy, etc.).
func GenerateTOTPSecret() (string, error) {
	b := make([]byte, 20)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b), nil
}

// FormatTOTPSecret groups a Base32 secret into 4-character blocks for easy manual entry.
func FormatTOTPSecret(secret string) string {
	s := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(secret), " ", ""))
	var parts []string
	for i := 0; i < len(s); i += 4 {
		end := i + 4
		if end > len(s) {
			end = len(s)
		}
		parts = append(parts, s[i:end])
	}
	return strings.Join(parts, " ")
}

// RenderQR renders uri as a scannable ANSI UTF-8 terminal QR code using
// qrencode if installed on PATH. Never writes the secret to disk.
func RenderQR(uri string) (string, bool) {
	bin, err := exec.LookPath("qrencode")
	if err != nil {
		return "", false
	}
	// #nosec G204 -- fixed binary looked up on PATH, argv-only, no shell
	out, err := exec.Command(bin, "-t", "ANSIUTF8", "-m", "2", "--", uri).Output()
	if err != nil || len(out) == 0 {
		return "", false
	}
	return string(out), true
}

// TOTPURI returns an otpauth:// URI for importing into an authenticator app.
func TOTPURI(account, secret string) string {
	if account == "" {
		account = "hloop"
	}
	return fmt.Sprintf("otpauth://totp/hloop:%s?secret=%s&issuer=hloop&algorithm=SHA1&digits=6&period=30",
		url.PathEscape(account), url.QueryEscape(strings.ToUpper(strings.TrimSpace(secret))))
}

// TOTPCode computes the 6-digit RFC 6238 TOTP code for secret at time t.
func TOTPCode(secret string, t time.Time) (string, error) {
	norm := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(secret), " ", ""))
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(norm)
	if err != nil {
		// Retry with standard padding if the user supplied padded base32.
		key, err = base32.StdEncoding.DecodeString(norm)
		if err != nil {
			return "", fmt.Errorf("invalid base32 TOTP secret: %w", err)
		}
	}
	counter := uint64(t.Unix() / totpPeriodSeconds)
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], counter)
	mac := hmac.New(sha1.New, key)
	_, _ = mac.Write(buf[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	code := (uint32(sum[offset]&0x7f)<<24 |
		uint32(sum[offset+1])<<16 |
		uint32(sum[offset+2])<<8 |
		uint32(sum[offset+3])) % 1000000
	return fmt.Sprintf("%06d", code), nil
}

// VerifyTOTPStep checks a 6-digit code against secret at time t, allowing ±1 step
// (30 seconds) of clock skew using constant-time comparison, and returns the
// accepted TOTP time step (counter) so callers can reject replayed codes.
func VerifyTOTPStep(secret, code string, t time.Time) (int64, bool) {
	code = strings.TrimSpace(code)
	if len(code) != 6 {
		return 0, false
	}
	for _, delta := range []int64{-1, 0, 1} {
		stepTime := t.Add(time.Duration(delta*totpPeriodSeconds) * time.Second)
		want, err := TOTPCode(secret, stepTime)
		if err != nil {
			return 0, false
		}
		if subtle.ConstantTimeCompare([]byte(want), []byte(code)) == 1 {
			return stepTime.Unix() / totpPeriodSeconds, true
		}
	}
	return 0, false
}

// VerifyTOTP checks a 6-digit code against secret at time t, allowing ±1 step
// (30 seconds) of clock skew using constant-time comparison.
func VerifyTOTP(secret, code string, t time.Time) bool {
	_, ok := VerifyTOTPStep(secret, code, t)
	return ok
}
