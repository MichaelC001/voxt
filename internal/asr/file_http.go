package asr

import (
	"bytes"
	"cmp"
	"context"
	"io"
	"net/http"
	"strings"
	"time"
)

// FileTransport sends a finished recording to a remote speech service.
// The provider chooses the endpoint, headers, payload and retry policy.
type FileTransport struct {
	provider string
	client   *http.Client
	endpoint string
	Key      string
}

// FileTransport checks the key and the provider's resolved endpoint.
func (cfg Config) FileTransport(provider, endpoint string) (*FileTransport, error) {
	key := strings.TrimSpace(cfg.Key)
	if key == "" {
		return nil, Errorf(provider, KindConfig, "no API key")
	}
	if _, err := CheckEndpoint(provider, endpoint, "https"); err != nil {
		return nil, err
	}
	client := cfg.HTTPClient
	if client == nil {
		client = NewHTTPClient(cfg.Proxy, 60*time.Second)
	}
	return &FileTransport{provider: provider, client: client, endpoint: endpoint, Key: key}, nil
}

func (t *FileTransport) Endpoint() string { return t.endpoint }

// FileContext supplies a deadline only if the caller didn't. OpenAI
// bounds each attempt separately; Gemini includes its fallback in one.
func FileContext(ctx context.Context) (context.Context, context.CancelFunc) {
	if _, ok := ctx.Deadline(); ok {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, 120*time.Second)
}

// FileResponse keeps the HTTP status separate from any code in the body.
type FileResponse struct {
	StatusCode int
	Status     string
	Body       []byte
}

func (r FileResponse) ErrorBody() (code, msg string) {
	code, msg = ErrorBody(r.Body)
	return code, cmp.Or(msg, r.Status)
}

// Post makes one attempt. Only the provider can tell whether a non-2xx
// response means silence or an error.
func (t *FileTransport) Post(ctx context.Context, body []byte, headers map[string]string) (FileResponse, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.endpoint, bytes.NewReader(body))
	if err != nil {
		return FileResponse{}, &Error{Kind: KindConfig, Provider: t.provider, Detail: "bad endpoint", Err: err}
	}
	for name, value := range headers {
		req.Header.Set(name, value)
	}
	req.Header.Set("User-Agent", "VoxtMini")
	resp, err := t.client.Do(req)
	if err != nil {
		return FileResponse{}, NetError(ctx, t.provider, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return FileResponse{}, NetError(ctx, t.provider, err)
	}
	return FileResponse{StatusCode: resp.StatusCode, Status: resp.Status, Body: raw}, nil
}
