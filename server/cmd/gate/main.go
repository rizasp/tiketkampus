//go:build js && wasm

// gate adalah bagian Go dari halaman petugas pintu. Program ini berjalan
// di dalam browser, tanpa jaringan dan tanpa halaman: ia hanya menerima
// gambar atau tulisan, dan menjawab dengan keputusan (Subbab 26.7).
//
//	npm run wasm     # dari web-react/
package main

import (
	"encoding/json"
	"fmt"
	"syscall/js"
	"time"

	"tiketkampus/internal/pass"
	"tiketkampus/internal/scan"
)

var door *pass.Door // nil sampai open dipanggil

func main() {
	js.Global().Set("gate", js.ValueOf(map[string]any{
		"open":  expose(open),
		"read":  expose(read),
		"check": expose(check),
	}))
	select {} // fungsi di atas tetap dapat dipanggil
}

// open menerima jawaban GET /api/v1/events/{id}/gate sebagai teks JSON.
func open(args []js.Value) (any, error) {
	var d pass.Door
	if err := json.Unmarshal([]byte(args[0].String()), &d); err != nil {
		return nil, err
	}
	if d.Event.ID == 0 || len(d.PublicKeys) == 0 {
		return nil, fmt.Errorf("data pintu tidak lengkap")
	}
	door = &d
	return nil, nil
}

// read mencari QR di gambar RGBA: (Uint8ClampedArray, lebar, tinggi).
// Hasilnya isi QR, atau "" bila tidak ada.
func read(args []js.Value) (any, error) {
	rgba := make([]byte, args[0].Length())
	js.CopyBytesToGo(rgba, args[0])
	text, _ := scan.QR(rgba, args[1].Int(), args[2].Int())
	return text, nil
}

// check memutuskan satu e-tiket: (isi QR, nama pintu, waktu dalam ms).
func check(args []js.Value) (any, error) {
	if door == nil {
		return nil, fmt.Errorf("open belum dipanggil")
	}
	at := time.UnixMilli(int64(args[2].Float())).UTC()
	out, err := json.Marshal(door.Admit(args[0].String(),
		args[1].String(), at))
	return string(out), err
}

// expose membungkus f supaya kesalahan dan panic menjadi {error}, bukan
// menghentikan seluruh program (Subbab 26.5).
func expose(f func([]js.Value) (any, error)) js.Func {
	return js.FuncOf(func(_ js.Value, args []js.Value) (result any) {
		defer func() {
			if p := recover(); p != nil {
				result = map[string]any{"error": fmt.Sprint(p)}
			}
		}()
		value, err := f(args)
		if err != nil {
			return map[string]any{"error": err.Error()}
		}
		return map[string]any{"value": value}
	})
}
