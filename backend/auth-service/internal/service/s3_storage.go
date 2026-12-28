package service

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/feature/s3/manager"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/google/uuid"

	"tembus/pkg/resilience"
)

// s3CallTimeout bounds an S3 call even when the caller's context has no
// deadline. The SDK has no default per-call timeout of its own.
const s3CallTimeout = 60 * time.Second

// s3Breaker guards all S3 object operations. Whether a stored object makes it
// to S3 is not something the handler can retry blindly from a dead upstream, so
// an open breaker turns save/delete into a fast, explicit failure.
var s3Breaker = resilience.NewCircuitBreaker(resilience.BreakerOptions{
	Name:             "s3_storage",
	FailureThreshold: 5,
	SuccessThreshold: 2,
	OpenTimeout:      30 * time.Second,
})

func recordS3Outcome(err error) {
	if err != nil {
		s3Breaker.RecordFailure()
	} else {
		s3Breaker.RecordSuccess()
	}
	if s3Breaker.State() == "open" {
		slog.Warn("provider_circuit_open", "provider", "s3", "breaker", s3Breaker.Name(), "state", s3Breaker.State())
	}
}

type S3Storage struct {
	client *s3.Client
	bucket string
	region string
}

func NewS3Storage(region, bucket string) (*S3Storage, error) {
	cfg, err := config.LoadDefaultConfig(context.TODO(), config.WithRegion(region))
	if err != nil {
		return nil, fmt.Errorf("unable to load SDK config: %w", err)
	}

	client := s3.NewFromConfig(cfg)
	return &S3Storage{
		client: client,
		bucket: bucket,
		region: region,
	}, nil
}

func (s *S3Storage) Save(ctx context.Context, filename string, content io.Reader) (string, error) {
	ext := safeStorageExtension(filename)
	if ext == "" {
		return "", fmt.Errorf("unsupported storage file extension")
	}
	newFilename := uuid.New().String() + ext

	if err := s3Breaker.Allow(); err != nil {
		return "", fmt.Errorf("S3 upload circuit open: %w", err)
	}
	uploadCtx, cancel := context.WithTimeout(ctx, s3CallTimeout)
	defer cancel()

	//nolint:staticcheck // Ignore SA1019 deprecation notice for now
	uploader := manager.NewUploader(s.client)
	//nolint:staticcheck // Ignore SA1019 deprecation notice for now
	_, err := uploader.Upload(uploadCtx, &s3.PutObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(newFilename),
		Body:   content,
	})

	if err != nil {
		recordS3Outcome(err)
		return "", fmt.Errorf("failed to upload to S3: %w", err)
	}
	recordS3Outcome(nil)

	return fmt.Sprintf("s3://%s/%s", s.bucket, newFilename), nil
}

func (s *S3Storage) Delete(ctx context.Context, fileID string) error {
	key := filepath.Base(fileID)
	if err := s3Breaker.Allow(); err != nil {
		return fmt.Errorf("S3 delete circuit open: %w", err)
	}
	deleteCtx, cancel := context.WithTimeout(ctx, s3CallTimeout)
	defer cancel()
	_, err := s.client.DeleteObject(deleteCtx, &s3.DeleteObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(key),
	})
	recordS3Outcome(err)
	return err
}

func (s *S3Storage) GetURL(ctx context.Context, fileID string) (string, error) {
	key := filepath.Base(fileID)
	return fmt.Sprintf("s3://%s/%s", s.bucket, key), nil
}

func (s *S3Storage) GeneratePresignedURL(ctx context.Context, key string, contentType string, expiryMinutes int) (string, error) {
	presignClient := s3.NewPresignClient(s.client)

	req, err := presignClient.PresignPutObject(ctx, &s3.PutObjectInput{
		Bucket:      aws.String(s.bucket),
		Key:         aws.String(key),
		ContentType: aws.String(contentType),
	}, s3.WithPresignExpires(time.Duration(expiryMinutes)*time.Minute))

	if err != nil {
		return "", fmt.Errorf("failed to generate presigned URL: %w", err)
	}
	return req.URL, nil
}
