package config

import (
	"testing"
	"time"
)

func TestLoad(t *testing.T) {
	env := map[string]string{
		"TIKET_ADDR":             ":9000",
		"TIKET_SHUTDOWN_TIMEOUT": "3s",
		"TIKET_DATABASE_URL":     "postgres://localhost/tiketkampus",
	}
	c, err := Load(func(k string) string { return env[k] })
	if err != nil {
		t.Fatal(err)
	}
	if c.Addr != ":9000" || c.ShutdownTimeout != 3*time.Second ||
		c.Env != "development" {
		t.Errorf("konfigurasi = %+v", c)
	}

	delete(env, "TIKET_DATABASE_URL")
	if _, err := Load(func(k string) string { return env[k] }); err == nil {
		t.Error("TIKET_DATABASE_URL kosong seharusnya ditolak")
	}
	env["TIKET_DATABASE_URL"] = "postgres://localhost/tiketkampus"
	env["TIKET_S3_BUCKET"] = "tiketkampus"
	if _, err := Load(func(k string) string { return env[k] }); err == nil {
		t.Error("bucket tanpa kunci akses seharusnya ditolak")
	}
	delete(env, "TIKET_S3_BUCKET")
	env["TIKET_VAPID_PUBLIC_KEY"] = "kunci"
	if _, err := Load(func(k string) string { return env[k] }); err == nil {
		t.Error("kunci VAPID tanpa pasangannya seharusnya ditolak")
	}
	delete(env, "TIKET_VAPID_PUBLIC_KEY")
	env["TIKET_PAYMENT_URL"] = "http://localhost:8090/bayar"
	if _, err := Load(func(k string) string { return env[k] }); err == nil {
		t.Error("gerbang pembayaran tanpa rahasia seharusnya ditolak")
	}
	delete(env, "TIKET_PAYMENT_URL")
	env["TIKET_ENV"] = "staging"
	if _, err := Load(func(k string) string { return env[k] }); err == nil {
		t.Error("TIKET_ENV tidak dikenal seharusnya ditolak")
	}
	delete(env, "TIKET_ENV")
	env["TIKET_CORS_ORIGINS"] = "http://localhost:5173, https://a.example"
	if c, err := Load(func(k string) string { return env[k] }); err != nil ||
		len(c.CORSOrigins) != 2 || c.CORSOrigins[1] != "https://a.example" {
		t.Errorf("CORS = %v, %v", c.CORSOrigins, err)
	}
	env["TIKET_CORS_ORIGINS"] = "https://a.example/app"
	if _, err := Load(func(k string) string { return env[k] }); err == nil {
		t.Error("origin dengan path seharusnya ditolak")
	}
	delete(env, "TIKET_CORS_ORIGINS")
	env["TIKET_ENV"] = "production"
	if _, err := Load(func(k string) string { return env[k] }); err == nil {
		t.Error("produksi tanpa TIKET_BASE_URL seharusnya ditolak")
	}
	env["TIKET_BASE_URL"] = "https://tiket.kampus.example/"
	if _, err := Load(func(k string) string { return env[k] }); err == nil {
		t.Error("TIKET_BASE_URL dengan / di akhir seharusnya ditolak")
	}
	env["TIKET_BASE_URL"] = "https://tiket.kampus.example"
	if c, err := Load(func(k string) string { return env[k] }); err != nil ||
		c.BaseURL != "https://tiket.kampus.example" {
		t.Errorf("BaseURL = %q, %v", c.BaseURL, err)
	}
}

func TestAssistant(t *testing.T) {
	env := map[string]string{"TIKET_DATABASE_URL": "x",
		"TIKET_LLM_URL": "https://llm.example/v1", "TIKET_LLM_KEY": "k",
		"TIKET_LLM_PRICE": "0.10,0.01,0.50", "TIKET_LLM_BUDGET": "0.25"}
	get := func(k string) string { return env[k] }
	c, err := Load(get)
	a := c.Assistant
	if err != nil || a.Price.Input != 100 || a.Price.Cached != 10 ||
		a.Price.Output != 500 || a.Limits.Budget != 250_000_000 ||
		a.Embed.Key != "k" {
		t.Fatalf("%+v %v", a, err)
	}
	// Kunci penyedia chat tidak boleh terkirim ke alamat lain.
	env["TIKET_EMBED_URL"] = "http://localhost:11434/v1"
	if c, _ = Load(get); c.Assistant.Embed.Key != "" {
		t.Fatal("kunci terkirim ke alamat embedding")
	}
	env["TIKET_LLM_PRICE"] = "gratis"
	if _, err = Load(get); err == nil {
		t.Fatal("harga salah diterima")
	}
}
