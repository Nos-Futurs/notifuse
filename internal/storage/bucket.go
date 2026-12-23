package storage

import (
	"context"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Notifuse/notifuse/internal/domain"
	"github.com/Notifuse/notifuse/pkg/safehttpclient"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
)

type Bucket struct {
	local  bool
	client *s3.Client
	name   *string
}
type Object struct {
	Key      string    `json:"key"`
	Size     int64     `json:"size"`
	Modified time.Time `json:"last_modified"`
}
type Listing struct {
	Objects  []Object `json:"objects"`
	Capped   bool     `json:"capped"`
	CutShort bool     `json:"cut_short"`
}
type Counts struct {
	Deleted      int `json:"deleted"`
	Failed       int `json:"failed"`
	DeletedFiles int `json:"deleted_files"`
	FailedFiles  int `json:"failed_files"`
}

var Incomplete = errors.New("folder too large or incomplete")

func Open(f domain.FileManagerSettings) (*Bucket, error) {
	u, e := url.Parse(f.Endpoint)
	if e != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "https" && u.Scheme != "http") || f.Bucket == "" || strings.ContainsAny(f.Bucket, "/:?#@") || f.Bucket == "." || f.Bucket == ".." || f.AccessKey == "" || f.SecretKey == "" {
		return nil, domain.NewValidationError("Check bucket, endpoint and credentials")
	}
	region := "us-east-1"
	if f.Region != nil && *f.Region != "" {
		region = *f.Region
	}
	local := strings.EqualFold(os.Getenv("FILE_STORAGE_ALLOW_PRIVATE_HOSTS"), "true")
	transport := safehttpclient.NewForStorage(local)
	transport.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	sdk := s3.New(s3.Options{BaseEndpoint: aws.String(strings.TrimRight(f.Endpoint, "/")), Region: region,
		Credentials: credentials.NewStaticCredentialsProvider(f.AccessKey, f.SecretKey, ""),
		HTTPClient:  transport, UsePathStyle: f.ForcePathStyle, RetryMaxAttempts: 2,
		RequestChecksumCalculation: aws.RequestChecksumCalculationWhenRequired})
	return &Bucket{local: local, client: sdk, name: aws.String(f.Bucket)}, nil
}

func valid(key string) bool {
	if len(key) == 0 || len(key) > 1024 || !utf8.ValidString(key) || strings.Contains(key, "\\") || strings.IndexFunc(key, unicode.IsControl) >= 0 {
		return false
	}
	for _, part := range strings.Split(strings.TrimSuffix(key, "/"), "/") {
		if part == "" || part == ".." || part == "." {
			return false
		}
	}
	return true
}

func (b *Bucket) List(ctx context.Context, prefix string) (Listing, error) {
	out := Listing{Objects: []Object{}}
	if prefix != "" && !valid(prefix) {
		return out, domain.NewValidationError("Invalid folder")
	}
	var cursor *string
	for page := 0; page < 100; page++ {
		data, err := b.client.ListObjectsV2(ctx, &s3.ListObjectsV2Input{Bucket: b.name, Prefix: aws.String(prefix), ContinuationToken: cursor})
		if err != nil {
			if page == 0 {
				return out, err
			}
			out.CutShort = true
			return out, nil
		}
		for _, item := range data.Contents {
			k := aws.ToString(item.Key)
			if !strings.HasPrefix(k, prefix) || !valid(k) {
				out.CutShort = true
				continue
			}
			if len(out.Objects) == 10000 {
				out.Capped = true
				return out, nil
			}
			out.Objects = append(out.Objects, Object{k, aws.ToInt64(item.Size), aws.ToTime(item.LastModified)})
		}
		if !aws.ToBool(data.IsTruncated) {
			return out, nil
		}
		next := data.NextContinuationToken
		if aws.ToString(next) == "" || aws.ToString(cursor) == *next {
			break
		}
		cursor = next
	}
	out.CutShort = true
	return out, nil
}

func (b *Bucket) probe(ctx context.Context, prefix string) (bool, error) {
	res, err := b.client.ListObjectsV2(ctx, &s3.ListObjectsV2Input{Bucket: b.name, Prefix: aws.String(prefix), MaxKeys: aws.Int32(1)})
	return err == nil && len(res.Contents) > 0, err
}

func (b *Bucket) Test(ctx context.Context) error { _, err := b.probe(ctx, ""); return err }
func (b *Bucket) Folder(ctx context.Context, key string) (string, error) {
	if !valid(key) || !strings.HasSuffix(key, "/") {
		return "", domain.NewValidationError("Invalid folder")
	}
	found, err := b.probe(ctx, key)
	if err != nil {
		return "", err
	}
	if found {
		return "exists", nil
	}
	_, err = b.client.PutObject(ctx, &s3.PutObjectInput{Bucket: b.name, Key: aws.String(key), Body: strings.NewReader("")})
	return "created", err
}

func (b *Bucket) Upload(ctx context.Context, key, kind string) (map[string]any, error) {
	if !valid(key) || strings.HasSuffix(key, "/") {
		return nil, domain.NewValidationError("Invalid file path")
	}
	if kind == "" {
		kind = "application/octet-stream"
	}
	media, params, err := mime.ParseMediaType(kind)
	if err != nil || !strings.Contains(media, "/") || strings.IndexFunc(kind, unicode.IsControl) >= 0 {
		return nil, domain.NewValidationError("Invalid file type")
	}
	kind = mime.FormatMediaType(media, params)
	const ttl = 5 * time.Minute
	req, err := s3.NewPresignClient(b.client).PresignPutObject(ctx, &s3.PutObjectInput{Bucket: b.name, Key: aws.String(key), ContentType: aws.String(kind)}, func(o *s3.PresignOptions) { o.Expires = ttl })
	if err != nil {
		return nil, err
	}
	// A signed PUT goes directly from the browser, outside our dialer.
	target, err := url.Parse(req.URL)
	if err != nil {
		return nil, err
	}
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, target.Hostname())
	if err != nil || len(ips) == 0 {
		return nil, errors.New("unresolved upload endpoint")
	}
	for _, ip := range ips {
		if !safehttpclient.AllowedStorageAddress(ip.IP, b.local) {
			return nil, safehttpclient.ErrPrivateIP
		}
	}
	headers := map[string]string{"Content-Type": kind}
	for k, values := range req.SignedHeader {
		if !strings.EqualFold(k, "host") {
			headers[k] = strings.Join(values, ",")
		}
	}
	return map[string]any{"url": req.URL, "headers": headers, "expires_at": time.Now().UTC().Add(ttl)}, nil
}

func (b *Bucket) DeleteFolder(ctx context.Context, prefix string) (Counts, error) {
	if !valid(prefix) || !strings.HasSuffix(prefix, "/") {
		return Counts{}, domain.NewValidationError("Choose a folder")
	}
	items, err := b.List(ctx, prefix)
	if err != nil {
		return Counts{}, err
	}
	if items.Capped || items.CutShort {
		return Counts{}, Incomplete
	}
	keys := make([]string, 0, len(items.Objects))
	for _, obj := range items.Objects {
		keys = append(keys, obj.Key)
	}
	return b.remove(ctx, keys)
}

func (b *Bucket) Delete(ctx context.Context, keys []string) (Counts, error) {
	if len(keys) == 0 || len(keys) > 1000 {
		return Counts{}, domain.NewValidationError("Select 1 to 1000 objects")
	}
	return b.remove(ctx, keys)
}

func (b *Bucket) remove(ctx context.Context, keys []string) (Counts, error) {
	var out Counts
	seen := map[string]bool{}
	ids := make([]types.ObjectIdentifier, 0, len(keys))
	for _, k := range keys {
		if !valid(k) {
			return out, domain.NewValidationError("Invalid key")
		}
		if !seen[k] {
			ids = append(ids, types.ObjectIdentifier{Key: aws.String(k)})
			seen[k] = true
		}
	}
	for len(ids) > 0 {
		batch := ids[:min(1000, len(ids))]
		res, err := b.client.DeleteObjects(ctx, &s3.DeleteObjectsInput{Bucket: b.name, Delete: &types.Delete{Objects: batch, Quiet: aws.Bool(false)}})
		if err != nil {
			return out, fmt.Errorf("delete batch: %w", err)
		}
		done := map[string]bool{}
		for _, d := range res.Deleted {
			done[aws.ToString(d.Key)] = true
		}
		for _, id := range batch {
			file := !strings.HasSuffix(*id.Key, "/")
			if done[*id.Key] {
				out.Deleted++
				if file {
					out.DeletedFiles++
				}
			} else {
				out.Failed++
				if file {
					out.FailedFiles++
				}
			}
		}
		ids = ids[len(batch):]
	}
	return out, nil
}
