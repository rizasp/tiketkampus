// Package kontrak memuat contoh setiap pesan dan jawaban yang
// menyeberang antarlayanan. Pengirim dan penerima diuji terhadap contoh
// yang sama, jadi perubahan yang memutus salah satunya terlihat di CI,
// bukan sesudah di-deploy (Subbab 24.6). Hanya dipakai test.
package kontrak

import (
	"embed"
	"encoding/json"
	"reflect"
	"testing"
)

//go:embed *.json
var files embed.FS

func example(t testing.TB, name string) (raw []byte, m map[string]any) {
	t.Helper()
	raw, err := files.ReadFile(name + ".json")
	if err == nil {
		err = json.Unmarshal(raw, &m)
	}
	if err != nil {
		t.Fatal(err)
	}
	return raw, m
}

func fields(t testing.TB, v any) (m map[string]any) {
	t.Helper()
	data, err := json.Marshal(v)
	if err == nil {
		err = json.Unmarshal(data, &m)
	}
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// Sends memeriksa pengirim. T adalah tipe yang ia kirim: nama dan bentuk
// setiap field harus sama dengan contoh, tidak kurang dan tidak lebih.
func Sends[T any](t testing.TB, name string) {
	t.Helper()
	raw, want := example(t, name)
	var v T
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if got := fields(t, v); !reflect.DeepEqual(got, want) {
		t.Errorf("%s: dikirim %v, kontrak %v", name, got, want)
	}
}

// Reads memeriksa penerima: setiap field yang ia baca ada di contoh.
// Field contoh yang tidak ia kenal dibiarkan. Hasil bacaannya
// dikembalikan untuk dipakai test berikutnya.
func Reads[T any](t testing.TB, name string) (v T) {
	t.Helper()
	raw, have := example(t, name)
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	for field, value := range fields(t, v) {
		if !reflect.DeepEqual(value, have[field]) {
			t.Errorf("%s: penerima mencari %q, kontrak berisi %v",
				name, field, have[field])
		}
	}
	return v
}
