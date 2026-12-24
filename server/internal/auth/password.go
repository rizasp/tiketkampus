package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

// Parameter argon2id minimum anjuran OWASP (lihat Program 9.4).
const (
	argonMemory  = 19 * 1024 // KiB
	argonTime    = 2
	argonThreads = 1
	argonKeyLen  = 32
)

var b64 = base64.RawStdEncoding

// HashPassword menghasilkan hash argon2id dalam format PHC.
func HashPassword(password string) string {
	salt := make([]byte, 16)
	// Sejak Go 1.24, rand.Read tidak pernah mengembalikan error: bila
	// sumber acak sistem gagal, program dihentikan, tidak diteruskan.
	rand.Read(salt)
	key := argon2.IDKey([]byte(password), salt, argonTime, argonMemory,
		argonThreads, argonKeyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argonMemory, argonTime, argonThreads,
		b64.EncodeToString(salt), b64.EncodeToString(key))
}

// CheckPassword membandingkan kata sandi dengan hash PHC argon2id.
func CheckPassword(password, encoded string) (bool, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" ||
		parts[2] != fmt.Sprintf("v=%d", argon2.Version) {
		return false, errors.New("format hash tidak dikenal")
	}
	var m, t uint32
	var p uint8
	_, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &m, &t, &p)
	if err != nil {
		return false, err
	}
	// Parameter dibaca dari basis data, jadi dibatasi dulu: hash yang
	// rusak atau dimanipulasi tidak boleh memicu panic (t atau p nol)
	// atau alokasi memori raksasa. Rentang ini kebijakan aplikasi kita.
	if m < 19*1024 || m > 256*1024 || t < 1 || t > 10 || p < 1 || p > 8 {
		return false, errors.New("parameter argon2id di luar batas")
	}
	salt, err := b64.DecodeString(parts[4])
	if err != nil || len(salt) != 16 {
		return false, errors.New("garam argon2id tidak sah")
	}
	want, err := b64.DecodeString(parts[5])
	if err != nil || len(want) != 32 {
		return false, errors.New("hash argon2id tidak sah")
	}
	got := argon2.IDKey([]byte(password), salt, t, m, p, 32)
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}
