package storage

import (
	"context"
	"github.com/Notifuse/notifuse/internal/domain"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/stretchr/testify/require"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (do roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return do(r) }
func fixture(t *testing.T) *Bucket {
	b, err := Open(domain.FileManagerSettings{Bucket: "assets", Endpoint: "https://127.0.0.1", SecretKey: "secret-credential", AccessKey: "key", ForcePathStyle: true})
	require.NoError(t, err)
	return b
}
func TestPresign(t *testing.T) {
	t.Setenv("FILE_STORAGE_ALLOW_PRIVATE_HOSTS", "false")
	_, blocked := fixture(t).Upload(t.Context(), "local.txt", "text/plain")
	require.Error(t, blocked)
	t.Setenv("FILE_STORAGE_ALLOW_PRIVATE_HOSTS", "true")
	b := fixture(t)
	ctx := context.Background()
	for _, key := range []string{"", "x/", "/x", "x/../y", "x/./y", "x//y", "x\\y", "x\ny", strings.Repeat("a", 1025)} {
		_, err := b.Upload(ctx, key, "text/plain")
		require.Error(t, err, key)
	}
	result, err := b.Upload(ctx, "été/news 1.png", "image/png")
	require.NoError(t, err)
	raw := result["url"].(string)
	u, err := url.Parse(raw)
	require.NoError(t, err)
	require.Equal(t, "/assets/été/news 1.png", u.Path)
	require.Equal(t, "300", u.Query().Get("X-Amz-Expires"))
	require.NotEmpty(t, u.Query().Get("X-Amz-Signature"))
	require.NotContains(t, raw, "secret-credential")
	require.WithinDuration(t, time.Now().Add(5*time.Minute), result["expires_at"].(time.Time), time.Second)
	require.Equal(t, "image/png", result["headers"].(map[string]string)["Content-Type"])
}

func TestFolderBoundaries(t *testing.T) {
	b := fixture(t)
	opts := b.client.Options()
	calls := 0
	incomplete := false
	opts.HTTPClient = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		calls++
		require.NotEmpty(t, r.Header.Get("Authorization"))
		var result string
		switch r.Method {
		case "GET":
			require.Equal(t, "images/", r.URL.Query().Get("prefix"))
			if r.URL.Query().Get("continuation-token") == "" {
				result = `<ListBucketResult><IsTruncated>true</IsTruncated><NextContinuationToken>two</NextContinuationToken><Contents><Key>images/</Key></Contents></ListBucketResult>`
			} else if incomplete {
				result = `<ListBucketResult><IsTruncated>true</IsTruncated><NextContinuationToken>two</NextContinuationToken></ListBucketResult>`
			} else {
				result = `<ListBucketResult><IsTruncated>false</IsTruncated><Contents><Key>images/a</Key></Contents><Contents><Key>images/b</Key></Contents></ListBucketResult>`
			}
		case "POST":
			body, err := io.ReadAll(r.Body)
			require.NoError(t, err)
			require.Contains(t, string(body), "<Key>images/a</Key>")
			result = `<DeleteResult><Deleted><Key>images/</Key></Deleted><Deleted><Key>images/a</Key></Deleted><Error><Key>images/b</Key><Code>AccessDenied</Code></Error></DeleteResult>`
		default:
			t.Fatal(r.Method)
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(result)), Request: r}, nil
	})}
	b.client = s3.New(opts)
	for _, prefix := range []string{"", "/", "images", "../", "images/../"} {
		_, err := b.DeleteFolder(t.Context(), prefix)
		require.Error(t, err)
	}
	require.Zero(t, calls)
	counts, err := b.DeleteFolder(t.Context(), "images/")
	require.NoError(t, err)
	require.Equal(t, Counts{Deleted: 2, Failed: 1, DeletedFiles: 1, FailedFiles: 1}, counts)
	require.Equal(t, 3, calls)
	incomplete = true
	_, err = b.DeleteFolder(t.Context(), "images/")
	require.ErrorIs(t, err, Incomplete)
	require.Equal(t, 5, calls)
}
