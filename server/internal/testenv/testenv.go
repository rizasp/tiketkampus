// Package testenv menyediakan layanan sungguhan untuk pengujian. Setiap
// layanan dinyalakan di container saat pertama kali dibutuhkan, dipakai
// bersama oleh semua paket dalam satu "go test", lalu dibuang.
package testenv

import (
	"context"
	"os"
	"testing"
	"time"

	tc "github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

// Service adalah satu layanan: image, port, dan tanda siapnya.
type Service struct {
	Env     string // bila terisi, alamat ini yang dipakai, tanpa container
	Name    string
	Image   string
	Port    string
	URL     func(hostPort string) string
	Ready   wait.Strategy
	Options []tc.ContainerCustomizer
}

var Postgres = Service{
	Env: "TIKET_TEST_DATABASE_URL", Name: "postgres",
	Image: "pgvector/pgvector:pg18", Port: "5432/tcp",
	URL: func(at string) string {
		return "postgres://postgres:tes@" + at + "/postgres"
	},
	// PostgreSQL menyala dua kali: sekali untuk menyiapkan datanya.
	Ready: wait.ForAll(
		wait.ForLog("ready to accept connections").WithOccurrence(2),
		wait.ForListeningPort("5432/tcp")),
	Options: []tc.ContainerCustomizer{
		tc.WithEnv(map[string]string{"POSTGRES_PASSWORD": "tes"}),
		// Datanya dibuang, jadi tidak perlu selamat dari listrik padam.
		tc.WithCmd("postgres", "-c", "fsync=off",
			"-c", "max_connections=300"),
	},
}

var RabbitMQ = Service{
	Env: "TIKET_TEST_AMQP_URL", Name: "rabbitmq",
	Image: "rabbitmq:4.4-management", Port: "5672/tcp",
	URL: func(at string) string {
		return "amqp://guest:guest@" + at + "/"
	},
	Ready: wait.ForLog("Server startup complete"),
}

var Redis = Service{
	Env: "TIKET_TEST_REDIS_URL", Name: "redis",
	Image: "redis:8-alpine", Port: "6379/tcp",
	URL:   func(at string) string { return "redis://" + at + "/0" },
	Ready: wait.ForLog("Ready to accept connections"),
}

// S3 berisi satu bucket bernama "tes".
var S3 = Service{
	Env: "TIKET_TEST_S3_ENDPOINT", Name: "s3",
	Image: "chrislusf/seaweedfs:4.58", Port: "8333/tcp",
	URL:   func(at string) string { return "http://" + at },
	Ready: wait.ForHTTP("/healthz").WithPort("8333/tcp"),
	Options: []tc.ContainerCustomizer{
		tc.WithCmd("mini", "-dir=/data", "-bucket=tes"),
		tc.WithEnv(map[string]string{"AWS_ACCESS_KEY_ID": "tes",
			"AWS_SECRET_ACCESS_KEY": "rahasia-tes"}),
	},
}

// Start mengembalikan alamat layanan. Dengan "go test -short" test-nya
// dilewati. Bila Docker tidak ada, test-nya GAGAL: test yang diam-diam
// dilewati terlihat sama dengan test yang lulus.
func Start(t testing.TB, s Service) string {
	t.Helper()
	if url := os.Getenv(s.Env); url != "" {
		return url
	}
	if testing.Short() {
		t.Skip("-short: test yang membutuhkan " + s.Name + " dilewati")
	}
	url, err := s.Run(context.Background())
	if err != nil {
		t.Fatalf("%s: %v\nNyalakan Docker, isi %s, atau pakai -short.",
			s.Name, err, s.Env)
	}
	return url
}

// Run menyalakan container, atau menemukan yang sudah dinyalakan paket
// lain. SessionID sama untuk semua proses dari satu "go test ./...".
func (s Service) Run(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	opts := append([]tc.ContainerCustomizer{
		tc.WithReuseByName("tiket-" + s.Name + "-" + tc.SessionID()[:12]),
		tc.WithExposedPorts(s.Port),
		tc.WithWaitStrategyAndDeadline(2*time.Minute, s.Ready),
	}, s.Options...)
	c, err := tc.Run(ctx, s.Image, opts...)
	if err != nil {
		return "", err
	}
	at, err := c.PortEndpoint(ctx, s.Port, "")
	return s.URL(at), err
}
