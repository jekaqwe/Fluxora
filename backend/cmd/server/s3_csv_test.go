package main

import (
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestEscapeS3KeyPreservesObjectPathSegments(t *testing.T) {
	got := escapeS3Key("avatars/42/photo image.png")
	want := "avatars/42/photo%20image.png"
	if got != want {
		t.Fatalf("escapeS3Key() = %q, want %q", got, want)
	}
}

func TestObjectURLUsesPathStyleAndEscapedKey(t *testing.T) {
	endpoint, err := url.Parse("https://s3.regru.cloud")
	if err != nil {
		t.Fatal(err)
	}
	store := &s3Store{endpoint: endpoint, bucket: "fluxora.su"}
	got := store.objectURL("goals/17/cover image.png")
	if got.EscapedPath() != "/fluxora.su/goals/17/cover%20image.png" {
		t.Fatalf("unexpected escaped path: %s", got.EscapedPath())
	}
	if got.Host != "s3.regru.cloud" {
		t.Fatalf("unexpected host: %s", got.Host)
	}
}

func TestSafeCSVCellPreventsFormulaInjection(t *testing.T) {
	for _, value := range []string{"=1+1", "+SUM(A1:A2)", "-2+3", "@HYPERLINK(1)"} {
		got := safeCSVCell(value)
		if got == value || got[0] != '\'' {
			t.Fatalf("safeCSVCell(%q) = %q, expected apostrophe prefix", value, got)
		}
	}
	if got := safeCSVCell("ordinary text"); got != "ordinary text" {
		t.Fatalf("safeCSVCell changed ordinary text: %q", got)
	}
}

func newTestS3Store(t *testing.T, handler http.Handler) (*s3Store, *httptest.Server) {
	t.Helper()
	server := httptest.NewServer(handler)
	endpoint, err := url.Parse(server.URL)
	if err != nil {
		server.Close()
		t.Fatal(err)
	}
	store := &s3Store{
		endpoint: endpoint,
		bucket:   "test-bucket",
		region:   "ru-1",
		access:   "test-access",
		secret:   "test-secret",
		client:   server.Client(),
	}
	return store, server
}

func assertS3Request(t *testing.T, r *http.Request, wantPath string) {
	t.Helper()
	if r.URL.EscapedPath() != wantPath {
		t.Errorf("request path = %q, want %q", r.URL.EscapedPath(), wantPath)
	}
	authorization := r.Header.Get("Authorization")
	if !strings.Contains(authorization, "Credential=test-access/") ||
		!strings.Contains(authorization, "/ru-1/s3/aws4_request") {
		t.Errorf("request is not signed with configured ru-1 region: %q", authorization)
	}
}

func TestS3PutReaderUsesSDKSignatureAndPathStyle(t *testing.T) {
	const payload = "streamed archive payload"
	var received string
	store, server := newTestS3Store(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertS3Request(t, r, "/test-bucket/backups/test.dump")
		if r.Method != http.MethodPut {
			t.Errorf("method = %s, want PUT", r.Method)
		}
		if r.ContentLength != int64(len(payload)) {
			t.Errorf("content length = %d, want %d", r.ContentLength, len(payload))
		}
		if r.Header.Get("X-Amz-Date") == "" {
			t.Error("missing X-Amz-Date header")
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read request body: %v", err)
			return
		}
		received = string(body)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	file, err := os.CreateTemp(t.TempDir(), "backup-*.dump")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if _, err := io.WriteString(file, payload); err != nil {
		t.Fatal(err)
	}
	info, err := file.Stat()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}

	if err := store.putReader(context.Background(), "backups/test.dump", "application/octet-stream", file, info.Size()); err != nil {
		t.Fatalf("putReader() error = %v", err)
	}
	if received != payload {
		t.Fatalf("uploaded body = %q, want %q", received, payload)
	}
}

type s3MultipartPart struct {
	PartNumber int    `xml:"PartNumber"`
	ETag       string `xml:"ETag"`
}

type s3MultipartCompletion struct {
	XMLName xml.Name          `xml:"CompleteMultipartUpload"`
	Parts   []s3MultipartPart `xml:"Part"`
}

func TestS3MultipartUploadUsesSDKAndCompletes(t *testing.T) {
	const partSize = int64(5 * 1024 * 1024)
	payload := strings.Repeat("a", int(partSize)) + strings.Repeat("b", int(partSize)) + "final-part"
	uploaded := make(map[int]string)

	store, server := newTestS3Store(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertS3Request(t, r, "/test-bucket/backups/large.dump")
		query := r.URL.Query()
		switch {
		case r.Method == http.MethodPost && query.Has("uploads"):
			_, _ = io.WriteString(w, `<InitiateMultipartUploadResult xmlns="http://s3.amazonaws.com/doc/2006-03-01/"><Bucket>test-bucket</Bucket><Key>backups/large.dump</Key><UploadId>test-upload-id</UploadId></InitiateMultipartUploadResult>`)
		case r.Method == http.MethodPut && query.Get("uploadId") == "test-upload-id":
			part, err := strconv.Atoi(query.Get("partNumber"))
			if err != nil {
				t.Errorf("invalid part number: %v", err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			body, err := io.ReadAll(r.Body)
			if err != nil {
				t.Errorf("read part: %v", err)
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			if int64(len(body)) != r.ContentLength {
				t.Errorf("part %d length mismatch: body=%d content-length=%d", part, len(body), r.ContentLength)
			}
			uploaded[part] = string(body)
			w.Header().Set("ETag", fmt.Sprintf("\"etag-%d\"", part))
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodPost && query.Get("uploadId") == "test-upload-id":
			body, err := io.ReadAll(r.Body)
			if err != nil {
				t.Errorf("read completion: %v", err)
			}
			var complete s3MultipartCompletion
			if err := xml.Unmarshal(body, &complete); err != nil {
				t.Errorf("decode completion: %v", err)
			}
			if len(complete.Parts) != 3 {
				t.Errorf("completion has %d parts, want 3", len(complete.Parts))
			}
			_, _ = io.WriteString(w, `<CompleteMultipartUploadResult xmlns="http://s3.amazonaws.com/doc/2006-03-01/"><Location>http://localhost/test-bucket/backups/large.dump</Location><Bucket>test-bucket</Bucket><Key>backups/large.dump</Key><ETag>"final-etag"</ETag></CompleteMultipartUploadResult>`)
		case r.Method == http.MethodDelete && query.Get("uploadId") == "test-upload-id":
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected multipart request: %s %s", r.Method, r.URL.String())
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer server.Close()

	reader := strings.NewReader(payload)
	if err := store.putReaderMultipartWithPartSize(context.Background(), "backups/large.dump", "application/octet-stream", reader, int64(len(payload)), partSize); err != nil {
		t.Fatalf("multipart upload failed: %v", err)
	}
	if uploaded[1] != strings.Repeat("a", int(partSize)) || uploaded[2] != strings.Repeat("b", int(partSize)) || uploaded[3] != "final-part" {
		t.Fatalf("multipart parts do not match source: sizes=%d,%d,%d", len(uploaded[1]), len(uploaded[2]), len(uploaded[3]))
	}
}

func TestS3ListGetDeleteAndPresignUseSDK(t *testing.T) {
	requests := 0
	store, server := newTestS3Store(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		switch r.Method {
		case http.MethodGet:
			if r.URL.Query().Get("list-type") == "2" {
				assertS3Request(t, r, "/test-bucket")
				_, _ = io.WriteString(w, `<ListBucketResult xmlns="http://s3.amazonaws.com/doc/2006-03-01/"><IsTruncated>false</IsTruncated><Contents><Key>backups/one.dump</Key></Contents></ListBucketResult>`)
				return
			}
			assertS3Request(t, r, "/test-bucket/backups/one.dump")
			_, _ = io.WriteString(w, "archive-data")
		case http.MethodDelete:
			assertS3Request(t, r, "/test-bucket/backups/one.dump")
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.String())
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	defer server.Close()

	keys, err := store.listKeys(context.Background(), "backups/")
	if err != nil {
		t.Fatalf("listKeys() error = %v", err)
	}
	if len(keys) != 1 || keys[0] != "backups/one.dump" {
		t.Fatalf("listKeys() = %#v", keys)
	}
	data, err := store.get(context.Background(), "backups/one.dump")
	if err != nil {
		t.Fatalf("get() error = %v", err)
	}
	if string(data) != "archive-data" {
		t.Fatalf("get() = %q", data)
	}
	if err := store.delete(context.Background(), "backups/one.dump"); err != nil {
		t.Fatalf("delete() error = %v", err)
	}

	signedURL, err := store.presignGet("backups/one.dump", 15*time.Minute)
	if err != nil {
		t.Fatalf("presignGet() error = %v", err)
	}
	parsed, err := url.Parse(signedURL)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Query().Get("X-Amz-Algorithm") != "AWS4-HMAC-SHA256" ||
		!strings.Contains(parsed.Query().Get("X-Amz-Credential"), "/ru-1/s3/aws4_request") {
		t.Fatalf("presigned URL does not use ru-1: %s", signedURL)
	}
	if requests != 3 {
		t.Fatalf("made %d requests, want 3", requests)
	}
}
