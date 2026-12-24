package storage_test

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"testing"
	"time"

	"tiketkampus/internal/storage"
	"tiketkampus/internal/testenv"
)

// TestS3 memakai object storage sungguhan, juga untuk URL bertanda
// tangan: tanda tangan yang salah hanya diketahui oleh servernya.
func TestS3(t *testing.T) {
	s := storage.NewS3(storage.Config{
		Endpoint:  testenv.Start(t, testenv.S3),
		Region:    "us-east-1",
		Bucket:    cmp.Or(os.Getenv("TIKET_TEST_S3_BUCKET"), "tes"),
		AccessKey: cmp.Or(os.Getenv("TIKET_TEST_S3_ACCESS_KEY"), "tes"),
		SecretKey: cmp.Or(os.Getenv("TIKET_TEST_S3_SECRET_KEY"),
			"rahasia-tes")})
	ctx := context.Background()
	key := "test/" + time.Now().Format("150405.000000") + ".txt"
	data := []byte("isi berkas contoh untuk pengujian object storage")

	if _, err := s.Stat(ctx, key); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("Stat sebelum unggah: err = %v", err)
	}
	url, err := s.PresignPut(ctx, key, "text/plain", int64(len(data)),
		time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest("PUT", url, bytes.NewReader(data))
	req.Header.Set("Content-Type", "text/plain")
	res, err := http.DefaultClient.Do(req)
	if err != nil || res.StatusCode != 200 {
		t.Fatalf("PUT: %v %v", res.Status, err)
	}
	res.Body.Close()

	obj, err := s.Stat(ctx, key)
	if err != nil || obj.Size != int64(len(data)) ||
		obj.ContentType != "text/plain" {
		t.Errorf("Stat = %+v, %v", obj, err)
	}
	head, err := s.Peek(ctx, key, 8)
	if err != nil || string(head) != "isi berk" {
		t.Errorf("Peek = %q, %v", head, err)
	}
	url, _ = s.PresignGet(ctx, key, time.Minute)
	res, err = http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if !bytes.Equal(got, data) {
		t.Errorf("unduhan = %q", got)
	}
}
