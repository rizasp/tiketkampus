// Package storage membungkus object storage yang kompatibel dengan S3
// (AWS S3, Cloudflare R2, SeaweedFS, MinIO, dan sebagainya).
package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/smithy-go"
)

// ErrNotFound dikembalikan Stat bila objek tidak ada.
var ErrNotFound = errors.New("objek tidak ditemukan")

// Object adalah metadata sebuah objek.
type Object struct {
	Size        int64
	ContentType string
}

// Config dibaca dari TIKET_S3_* oleh paket config.
type Config struct {
	Endpoint  string // kosong = AWS S3
	Region    string
	Bucket    string
	AccessKey string
	SecretKey string
}

type S3 struct {
	client  *s3.Client
	presign *s3.PresignClient
	bucket  string
}

func NewS3(c Config) *S3 {
	client := s3.New(s3.Options{
		Region: c.Region,
		Credentials: credentials.NewStaticCredentialsProvider(
			c.AccessKey, c.SecretKey, ""),
	}, func(o *s3.Options) {
		if c.Endpoint != "" {
			o.BaseEndpoint = aws.String(c.Endpoint)
			o.UsePathStyle = true
		}
	})
	return &S3{client: client, presign: s3.NewPresignClient(client),
		bucket: c.Bucket}
}

// PresignPut membuat URL unggah untuk satu kunci, satu Content-Type,
// dan satu ukuran. Klien yang mengirim jenis atau ukuran lain ditolak
// oleh object storage karena tanda tangannya tidak cocok.
func (s *S3) PresignPut(ctx context.Context, key, contentType string,
	size int64, ttl time.Duration) (string, error) {
	req, err := s.presign.PresignPutObject(ctx, &s3.PutObjectInput{
		Bucket:        aws.String(s.bucket),
		Key:           aws.String(key),
		ContentType:   aws.String(contentType),
		ContentLength: aws.Int64(size),
	}, s3.WithPresignExpires(ttl))
	if err != nil {
		return "", err
	}
	return req.URL, nil
}

// PresignGet membuat URL unduh yang berlaku selama ttl.
func (s *S3) PresignGet(ctx context.Context, key string,
	ttl time.Duration) (string, error) {
	req, err := s.presign.PresignGetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(key),
	}, s3.WithPresignExpires(ttl))
	if err != nil {
		return "", err
	}
	return req.URL, nil
}

// Stat membaca metadata objek dengan HEAD.
func (s *S3) Stat(ctx context.Context, key string) (Object, error) {
	out, err := s.client.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(key),
	})
	var apiErr smithy.APIError
	if errors.As(err, &apiErr) && apiErr.ErrorCode() == "NotFound" {
		return Object{}, ErrNotFound
	}
	if err != nil {
		return Object{}, err
	}
	return Object{Size: aws.ToInt64(out.ContentLength),
		ContentType: aws.ToString(out.ContentType)}, nil
}

// Peek membaca paling banyak n byte pertama objek dengan request
// Range, misalnya untuk memeriksa jenis berkas dari isinya.
func (s *S3) Peek(ctx context.Context, key string, n int64) ([]byte,
	error) {
	out, err := s.client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(key),
		Range:  aws.String(fmt.Sprintf("bytes=0-%d", n-1)),
	})
	if err != nil {
		return nil, err
	}
	defer out.Body.Close()
	return io.ReadAll(io.LimitReader(out.Body, n))
}

// Origin adalah skema dan host tempat browser mengambil berkas, untuk
// Content-Security-Policy. Bentuknya bergantung pada penyedia, jadi
// diambil dari URL bertanda tangan yang sesungguhnya.
func (s *S3) Origin(ctx context.Context) (string, error) {
	signed, err := s.PresignGet(ctx, "x", time.Minute)
	if err != nil {
		return "", err
	}
	u, err := url.Parse(signed)
	if err != nil {
		return "", err
	}
	return u.Scheme + "://" + u.Host, nil
}
