// Package pass memuat aturan e-tiket yang dapat diperiksa tanpa bertanya
// kepada siapa pun. Paket yang sama dipakai server, dan dikompilasi
// menjadi WebAssembly untuk ponsel petugas pintu (Subbab 26.7). Isinya
// hanya hitungan: tidak ada jaringan, berkas, atau jam.
package pass

import (
	"crypto/ed25519"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"strings"
)

// Ticket adalah isi satu e-tiket bertanda tangan.
type Ticket struct {
	EventID int
	TypeID  int
	Code    string // "TK-" dan 12 karakter; yang tercetak di bawah QR
}

const (
	version = "TK1:" // bentuk isi QR; ikut ditandatangani
	prefix  = "TK-"
	codeLen = 12
	bodyLen = 4 + 4 + codeLen
)

// QR menyimpan huruf besar dan angka lebih hemat daripada huruf kecil.
var text = base32.StdEncoding.WithPadding(base32.NoPadding)

var (
	ErrForged = errors.New("tanda tangan e-tiket tidak cocok")
	ErrFormat = errors.New("bukan e-tiket TiketKampus")
)

// Signer memegang kunci rahasia. Hanya server yang mempunyainya.
type Signer struct {
	key    ed25519.PrivateKey
	public [][]byte
}

// NewSigner membaca benih 32 byte dalam base64, keluaran perintah
// "tiketkampus kunci". Bila ada beberapa, dipisah koma, yang pertama
// dipakai menandatangani; sisanya kunci lama yang e-tiketnya masih laku.
func NewSigner(seeds string) (*Signer, error) {
	s := &Signer{}
	for seed := range strings.SplitSeq(seeds, ",") {
		b, err := base64.StdEncoding.DecodeString(seed)
		if err != nil || len(b) != ed25519.SeedSize {
			return nil, errors.New("bukan benih Ed25519 32 byte " +
				"dalam base64")
		}
		key := ed25519.NewKeyFromSeed(b)
		if s.key == nil {
			s.key = key
		}
		s.public = append(s.public, key.Public().(ed25519.PublicKey))
	}
	return s, nil
}

// Public adalah kunci-kunci yang boleh diketahui siapa saja.
func (s *Signer) Public() [][]byte { return s.public }

// Sign membuat isi QR untuk satu e-tiket. Kode yang bentuknya tidak
// dikenal tidak ditandatangani; hasilnya "".
func (s *Signer) Sign(t Ticket) string {
	code, ok := strings.CutPrefix(t.Code, prefix)
	if !ok || len(code) != codeLen {
		return ""
	}
	body := make([]byte, 0, bodyLen+ed25519.SignatureSize)
	body = binary.BigEndian.AppendUint32(body, uint32(t.EventID))
	body = binary.BigEndian.AppendUint32(body, uint32(t.TypeID))
	body = append(body, code...)
	sig := ed25519.Sign(s.key, append([]byte(version), body...))
	return version + text.EncodeToString(append(body, sig...))
}

// SignAll menandatangani semua kode satu pesanan.
func (s *Signer) SignAll(eventID, typeID int, codes []string) []string {
	list := make([]string, len(codes))
	for i, code := range codes {
		list[i] = s.Sign(Ticket{eventID, typeID, code})
	}
	return list
}

// Open membaca isi QR dan memeriksa tanda tangannya dengan salah satu
// kunci publik.
func Open(qr string, keys [][]byte) (Ticket, error) {
	data, ok := strings.CutPrefix(qr, version)
	if !ok {
		return Ticket{}, ErrFormat
	}
	b, err := text.DecodeString(data)
	if err != nil || len(b) != bodyLen+ed25519.SignatureSize ||
		text.EncodeToString(b) != data { // hanya satu cara menulisnya
		return Ticket{}, ErrForged
	}
	body, sig := b[:bodyLen], b[bodyLen:]
	signed := append([]byte(version), body...)
	for _, key := range keys {
		if len(key) == ed25519.PublicKeySize &&
			ed25519.Verify(key, signed, sig) {
			return Ticket{
				EventID: int(binary.BigEndian.Uint32(body)),
				TypeID:  int(binary.BigEndian.Uint32(body[4:])),
				Code:    prefix + string(body[8:]),
			}, nil
		}
	}
	return Ticket{}, ErrForged
}

// Code merapikan kode yang diketik petugas. Hasilnya "" bila bentuknya
// bukan kode tiket.
func Code(typed string) string {
	s := strings.ToUpper(strings.Join(strings.Fields(typed), ""))
	s = strings.ReplaceAll(strings.TrimPrefix(s, "TK"), "-", "")
	if len(s) != codeLen || strings.Trim(s,
		"ABCDEFGHIJKLMNOPQRSTUVWXYZ234567") != "" {
		return ""
	}
	return prefix + s
}
