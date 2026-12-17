package infrastructure

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	domain "docuask/Domain"
)

// StorageConfig configures the binary ObjectStore (local or cloudinary).
type StorageConfig struct {
	Provider            string
	UploadDir           string
	CloudinaryCloudName string
	CloudinaryAPIKey    string
	CloudinaryAPISecret string
	Timeout             time.Duration
}

// NewObjectStore constructs the configured ObjectStore.
func NewObjectStore(cfg StorageConfig) (domain.ObjectStore, error) {
	provider := strings.ToLower(strings.TrimSpace(cfg.Provider))
	if provider == "" {
		provider = "local"
	}

	switch provider {
	case "local":
		return NewLocalObjectStore(cfg.UploadDir)
	case "cloudinary":
		return NewCloudinaryObjectStore(cfg.CloudinaryCloudName, cfg.CloudinaryAPIKey, cfg.CloudinaryAPISecret, cfg.Timeout)
	default:
		return nil, fmt.Errorf("unknown STORAGE_PROVIDER %q (must be local or cloudinary)", cfg.Provider)
	}
}

// LocalObjectStore stores uploaded files under a local directory (for tests, CI, and local dev).
type LocalObjectStore struct {
	baseDir string
}

var _ domain.ObjectStore = (*LocalObjectStore)(nil)

// NewLocalObjectStore creates a LocalObjectStore rooted at baseDir.
func NewLocalObjectStore(baseDir string) (*LocalObjectStore, error) {
	if strings.TrimSpace(baseDir) == "" {
		baseDir = "./uploads"
	}
	abs, err := filepath.Abs(baseDir)
	if err != nil {
		return nil, fmt.Errorf("resolve upload dir: %w", err)
	}
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return nil, fmt.Errorf("create upload dir: %w", err)
	}
	return &LocalObjectStore{baseDir: abs}, nil
}

func (s *LocalObjectStore) resolvePath(key string) (string, error) {
	cleaned := filepath.Clean(strings.TrimLeft(key, "/\\"))
	if cleaned == "." || strings.HasPrefix(cleaned, "..") {
		return "", errors.New("invalid object key")
	}
	full := filepath.Join(s.baseDir, cleaned)
	rel, err := filepath.Rel(s.baseDir, full)
	if err != nil || strings.HasPrefix(rel, "..") {
		return "", errors.New("object key escapes base directory")
	}
	return full, nil
}

func (s *LocalObjectStore) Put(_ context.Context, key string, data []byte) error {
	full, err := s.resolvePath(key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return fmt.Errorf("create parent dir: %w", err)
	}
	return os.WriteFile(full, data, 0o600)
}

func (s *LocalObjectStore) Get(_ context.Context, key string) ([]byte, error) {
	full, err := s.resolvePath(key)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(full)
}

func (s *LocalObjectStore) Delete(_ context.Context, key string) error {
	full, err := s.resolvePath(key)
	if err != nil {
		return err
	}
	err = os.Remove(full)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// CloudinaryObjectStore stores raw documents in Cloudinary (FR-11, FR-15).
type CloudinaryObjectStore struct {
	cloudName  string
	apiKey     string
	apiSecret  string
	apiBaseURL string
	resBaseURL string
	httpClient *http.Client
}

var _ domain.ObjectStore = (*CloudinaryObjectStore)(nil)

// NewCloudinaryObjectStore constructs a Cloudinary raw object store.
func NewCloudinaryObjectStore(cloudName, apiKey, apiSecret string, timeout time.Duration) (*CloudinaryObjectStore, error) {
	cloudName = strings.TrimSpace(cloudName)
	apiKey = strings.TrimSpace(apiKey)
	apiSecret = strings.TrimSpace(apiSecret)
	if cloudName == "" || apiKey == "" || apiSecret == "" {
		return nil, errors.New("CLOUDINARY_CLOUD_NAME, CLOUDINARY_API_KEY, and CLOUDINARY_API_SECRET are required")
	}
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	return &CloudinaryObjectStore{
		cloudName:  cloudName,
		apiKey:     apiKey,
		apiSecret:  apiSecret,
		apiBaseURL: "https://api.cloudinary.com/v1_1",
		resBaseURL: "https://res.cloudinary.com",
		httpClient: &http.Client{Timeout: timeout},
	}, nil
}

func (c *CloudinaryObjectStore) signParams(publicID, timestamp string) string {
	raw := fmt.Sprintf("public_id=%s&timestamp=%s%s", publicID, timestamp, c.apiSecret)
	sum := sha1.Sum([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func (c *CloudinaryObjectStore) Put(ctx context.Context, key string, data []byte) error {
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	sig := c.signParams(key, ts)

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	_ = writer.WriteField("public_id", key)
	_ = writer.WriteField("timestamp", ts)
	_ = writer.WriteField("api_key", c.apiKey)
	_ = writer.WriteField("signature", sig)

	part, err := writer.CreateFormFile("file", filepath.Base(key))
	if err != nil {
		return fmt.Errorf("create multipart file: %w", err)
	}
	if _, err := part.Write(data); err != nil {
		return fmt.Errorf("write multipart file: %w", err)
	}
	if err := writer.Close(); err != nil {
		return fmt.Errorf("close multipart writer: %w", err)
	}

	endpoint := fmt.Sprintf("%s/%s/raw/upload", c.apiBaseURL, c.cloudName)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, &body)
	if err != nil {
		return fmt.Errorf("build cloudinary upload request: %w", err)
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("cloudinary upload: %w", err)
	}
	defer resp.Body.Close()

	respBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("cloudinary upload failed (%d): %s", resp.StatusCode, strings.TrimSpace(string(respBytes)))
	}
	return nil
}

func (c *CloudinaryObjectStore) Get(ctx context.Context, key string) ([]byte, error) {
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	rawSig := fmt.Sprintf("public_id=%s&timestamp=%s&type=upload%s", key, ts, c.apiSecret)
	sum := sha1.Sum([]byte(rawSig))
	sig := hex.EncodeToString(sum[:])

	params := url.Values{}
	params.Set("api_key", c.apiKey)
	params.Set("public_id", key)
	params.Set("timestamp", ts)
	params.Set("type", "upload")
	params.Set("signature", sig)

	endpoint := fmt.Sprintf("%s/%s/raw/download?%s", c.apiBaseURL, c.cloudName, params.Encode())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("build cloudinary download request: %w", err)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("cloudinary download: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		bodyBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("cloudinary download failed with status %d: %s", resp.StatusCode, strings.TrimSpace(string(bodyBytes)))
	}
	return io.ReadAll(io.LimitReader(resp.Body, 25<<20))
}

func (c *CloudinaryObjectStore) Delete(ctx context.Context, key string) error {
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	sig := c.signParams(key, ts)

	form := url.Values{}
	form.Set("public_id", key)
	form.Set("timestamp", ts)
	form.Set("api_key", c.apiKey)
	form.Set("signature", sig)

	endpoint := fmt.Sprintf("%s/%s/raw/destroy", c.apiBaseURL, c.cloudName)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return fmt.Errorf("build cloudinary delete request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("cloudinary delete: %w", err)
	}
	defer resp.Body.Close()

	respBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("cloudinary delete failed (%d): %s", resp.StatusCode, strings.TrimSpace(string(respBytes)))
	}

	var parsed struct {
		Result string `json:"result"`
	}
	_ = json.Unmarshal(respBytes, &parsed)
	return nil
}
