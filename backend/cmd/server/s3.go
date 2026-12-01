package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/feature/s3/manager"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

type s3Store struct {
	endpoint *url.URL
	bucket   string
	region   string
	access   string
	secret   string

	client *http.Client
	sdk    *s3.Client
}

func newS3Store() (*s3Store, error) {
	endpointValue := strings.TrimSpace(os.Getenv("S3_ENDPOINT"))
	bucket := strings.TrimSpace(os.Getenv("S3_BUCKET"))
	region := strings.TrimSpace(os.Getenv("S3_REGION"))
	access := strings.TrimSpace(os.Getenv("S3_ACCESS_KEY_ID"))
	secret := strings.TrimSpace(os.Getenv("S3_SECRET_ACCESS_KEY"))
	if endpointValue == "" || bucket == "" || region == "" || access == "" || secret == "" {
		return nil, errors.New("S3 is not configured")
	}

	endpoint, err := url.Parse(endpointValue)
	if err != nil || endpoint.Scheme != "https" || endpoint.Host == "" ||
		endpoint.User != nil || endpoint.RawQuery != "" || endpoint.Fragment != "" {
		return nil, errors.New("invalid S3 endpoint: HTTPS URL without user info, query, or fragment is required")
	}

	store := &s3Store{
		endpoint: endpoint,
		bucket:   bucket,
		region:   region,
		access:   access,
		secret:   secret,
		client:   &http.Client{Timeout: 30 * time.Second},
	}
	client, err := store.newSDKClient()
	if err != nil {
		return nil, fmt.Errorf("initialize S3 client: %w", err)
	}
	store.sdk = client
	return store, nil
}

func (s *s3Store) newSDKClient() (*s3.Client, error) {
	if s.endpoint == nil {
		return nil, errors.New("S3 endpoint is not configured")
	}
	if s.client == nil {
		s.client = &http.Client{Timeout: 30 * time.Second}
	}

	cfg, err := config.LoadDefaultConfig(
		context.Background(),
		config.WithRegion(s.region),
		config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(s.access, s.secret, "")),
		config.WithHTTPClient(s.client),
	)
	if err != nil {
		return nil, fmt.Errorf("load AWS SDK configuration: %w", err)
	}
	// Older S3-compatible providers may not implement optional checksum
	// extensions. Keep SDK checksums enabled only when the S3 API requires them.
	cfg.RequestChecksumCalculation = aws.RequestChecksumCalculationWhenRequired
	cfg.ResponseChecksumValidation = aws.ResponseChecksumValidationWhenRequired

	// REG.RU uses a path-style S3 endpoint. Keep the configured signing region
	// (ru-1) exactly as supplied instead of deriving it from the endpoint host.
	return s3.NewFromConfig(cfg, func(options *s3.Options) {
		options.BaseEndpoint = aws.String(s.endpoint.String())
		options.UsePathStyle = true
	}), nil
}

func (s *s3Store) s3Client() (*s3.Client, error) {
	if s.sdk != nil {
		return s.sdk, nil
	}
	return s.newSDKClient()
}

func escapeS3Key(key string) string {
	parts := strings.Split(key, "/")
	for i := range parts {
		parts[i] = url.PathEscape(parts[i])
	}
	return strings.Join(parts, "/")
}

// objectURL is retained as a small path-style URL helper for regression tests.
// Requests themselves are built and signed by the AWS SDK.
func (s *s3Store) objectURL(key string) *url.URL {
	u := *s.endpoint
	basePath := strings.TrimRight(u.EscapedPath(), "/")
	u.RawPath = basePath + "/" + url.PathEscape(s.bucket) + "/" + escapeS3Key(key)
	decodedPath, _ := url.PathUnescape(u.RawPath)
	u.Path = decodedPath
	u.RawQuery = ""
	u.Fragment = ""
	return &u
}

func (s *s3Store) put(ctx context.Context, key, contentType string, data []byte) error {
	return s.putReader(ctx, key, contentType, bytes.NewReader(data), int64(len(data)))
}

const s3SinglePutLimit int64 = 5_000_000_000
const s3MultipartPartSize int64 = 64 * 1024 * 1024
const s3MaximumObjectSize int64 = 5_000_000_000_000

func s3PutBody(body io.ReadSeeker, size int64) (io.Reader, error) {
	if _, err := body.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	if readerAt, ok := body.(io.ReaderAt); ok {
		return io.NewSectionReader(readerAt, 0, size), nil
	}
	return io.LimitReader(body, size), nil
}

func (s *s3Store) putReader(ctx context.Context, key, contentType string, body io.ReadSeeker, size int64) error {
	if size < 0 || size > s3MaximumObjectSize {
		return errors.New("S3 object size is outside the supported range")
	}
	if size > s3SinglePutLimit {
		return s.putReaderMultipart(ctx, key, contentType, body, size)
	}

	client, err := s.s3Client()
	if err != nil {
		return err
	}
	requestBody, err := s3PutBody(body, size)
	if err != nil {
		return err
	}
	input := &s3.PutObjectInput{
		Bucket:        aws.String(s.bucket),
		Key:           aws.String(key),
		Body:          requestBody,
		ContentLength: aws.Int64(size),
	}
	if contentType != "" {
		input.ContentType = aws.String(contentType)
	}
	_, err = client.PutObject(ctx, input)
	if err != nil {
		return fmt.Errorf("S3 put failed: %w", err)
	}
	return nil
}

func (s *s3Store) putReaderMultipart(ctx context.Context, key, contentType string, body io.ReadSeeker, size int64) error {
	return s.putReaderMultipartWithPartSize(ctx, key, contentType, body, size, s3MultipartPartSize)
}

func (s *s3Store) putReaderMultipartWithPartSize(ctx context.Context, key, contentType string, body io.ReadSeeker, size, partSize int64) error {
	readerAt, ok := body.(io.ReaderAt)
	if !ok {
		return errors.New("multipart S3 upload requires a seekable ReaderAt source")
	}
	if size <= 0 || size > s3MaximumObjectSize || partSize < 5*1024*1024 {
		return errors.New("invalid multipart S3 upload size")
	}

	const maxParts = int64(manager.MaxUploadParts)
	partCount := (size + partSize - 1) / partSize
	if partCount > maxParts {
		partSize = (size + maxParts - 1) / maxParts
		partCount = (size + partSize - 1) / partSize
	}
	if partSize > 5_000_000_000 || partCount > maxParts {
		return errors.New("multipart S3 upload exceeds supported part limits")
	}

	client, err := s.s3Client()
	if err != nil {
		return err
	}
	uploader := manager.NewUploader(client, func(options *manager.Uploader) {
		options.PartSize = partSize
		options.Concurrency = 1
		options.RequestChecksumCalculation = aws.RequestChecksumCalculationWhenRequired
	})
	input := &s3.PutObjectInput{
		Bucket:        aws.String(s.bucket),
		Key:           aws.String(key),
		Body:          io.NewSectionReader(readerAt, 0, size),
		ContentLength: aws.Int64(size),
	}
	if contentType != "" {
		input.ContentType = aws.String(contentType)
	}
	if _, err := uploader.Upload(ctx, input); err != nil {
		return fmt.Errorf("S3 multipart upload failed: %w", err)
	}
	return nil
}

func (s *s3Store) delete(ctx context.Context, key string) error {
	client, err := s.s3Client()
	if err != nil {
		return err
	}
	_, err = client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return fmt.Errorf("S3 delete failed: %w", err)
	}
	return nil
}

func (s *s3Store) listKeys(ctx context.Context, prefix string) ([]string, error) {
	client, err := s.s3Client()
	if err != nil {
		return nil, err
	}

	keys := make([]string, 0)
	paginator := s3.NewListObjectsV2Paginator(client, &s3.ListObjectsV2Input{
		Bucket: aws.String(s.bucket),
		Prefix: aws.String(prefix),
	})
	for paginator.HasMorePages() {
		page, err := paginator.NextPage(ctx)
		if err != nil {
			return nil, fmt.Errorf("S3 list failed: %w", err)
		}
		for _, item := range page.Contents {
			if item.Key != nil {
				keys = append(keys, *item.Key)
			}
		}
	}
	return keys, nil
}

func (s *s3Store) get(ctx context.Context, key string) ([]byte, error) {
	client, err := s.s3Client()
	if err != nil {
		return nil, err
	}
	output, err := client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return nil, fmt.Errorf("S3 get failed: %w", err)
	}
	defer output.Body.Close()

	body, err := io.ReadAll(io.LimitReader(output.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("read S3 object: %w", err)
	}
	return body, nil
}

func (s *s3Store) presignGet(key string, lifetime time.Duration) (string, error) {
	client, err := s.s3Client()
	if err != nil {
		return "", err
	}
	presigner := s3.NewPresignClient(client)
	request, err := presigner.PresignGetObject(
		context.Background(),
		&s3.GetObjectInput{
			Bucket: aws.String(s.bucket),
			Key:    aws.String(key),
		},
		s3.WithPresignExpires(lifetime),
	)
	if err != nil {
		return "", fmt.Errorf("presign S3 download: %w", err)
	}
	return request.URL, nil
}

func randomObjectID() (string, error) {
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(value[:]), nil
}

// These response shapes are used by the local multipart protocol regression test.
type s3MultipartPart struct {
	PartNumber int    `xml:"PartNumber"`
	ETag       string `xml:"ETag"`
}

type s3MultipartCompletion struct {
	XMLName xml.Name          `xml:"CompleteMultipartUpload"`
	Parts   []s3MultipartPart `xml:"Part"`
}
