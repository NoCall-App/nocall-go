// Package nocall is the Go client for the NoCall API.
package nocall

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	version = "0.1.0"
	maxWait = 30 * time.Second
)

var toolName = regexp.MustCompile(`^[a-z0-9-]+$`)

// Error is an error answer of the API.
type Error struct {
	Status    int             `json:"-"`
	Code      string          `json:"code"`
	Message   string          `json:"message"`
	RequestID string          `json:"requestId"`
	Details   json.RawMessage `json:"details"`
	// RetryAfter is nil when the API did not send it.
	RetryAfter *time.Duration `json:"-"`
}

func (e *Error) Error() string {
	return fmt.Sprintf("nocall: %s (%d): %s", e.Code, e.Status, e.Message)
}

// Response holds the raw result, to decode into your own type, and its metadata.
type Response struct {
	Result json.RawMessage
	Meta   Meta
}

// Decode reads the result into v.
func (r *Response) Decode(v any) error { return json.Unmarshal(r.Result, v) }

// Meta is the request id and the credits used.
type Meta struct {
	RequestID    string `json:"requestId"`
	UnitsCharged int    `json:"unitsCharged"`
	Usage        *Usage `json:"usage"`
}

// Usage is the credit balance after the request.
type Usage struct {
	PeriodStart    string `json:"periodStart"`
	UnitLimit      int    `json:"unitLimit"`
	UnitsUsed      int    `json:"unitsUsed"`
	UnitsRemaining int    `json:"unitsRemaining"`
}

// BulkInput is one number of a bulk lookup.
type BulkInput struct {
	Phone   string `json:"phone"`
	Country string `json:"country,omitempty"`
}

// Client calls the API. It is safe for concurrent use.
type Client struct {
	// BaseURL, HTTPClient and MaxRetries can be changed before the first call.
	BaseURL    string
	HTTPClient *http.Client
	MaxRetries int
	apiKey     string
}

// New returns a client. An empty apiKey reads NOCALL_API_KEY.
func New(apiKey string) (*Client, error) {
	if apiKey == "" {
		apiKey = os.Getenv("NOCALL_API_KEY")
	}
	if apiKey == "" {
		return nil, errors.New("nocall: pass an API key or set NOCALL_API_KEY")
	}
	return &Client{
		BaseURL: "https://api.nocall.io",
		HTTPClient: &http.Client{
			Timeout:       30 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		MaxRetries: 2,
		apiKey:     apiKey,
	}, nil
}

type keyContext struct{}

// WithIdempotencyKey sets the key of the next call instead of a generated one.
func WithIdempotencyKey(ctx context.Context, key string) context.Context {
	return context.WithValue(ctx, keyContext{}, key)
}

// Call runs any tool, for example "sms-check". input is encoded as JSON.
func (c *Client) Call(ctx context.Context, tool string, input any) (*Response, error) {
	if !toolName.MatchString(tool) {
		return nil, fmt.Errorf("nocall: invalid tool %q", tool)
	}
	if input == nil {
		input = struct{}{}
	}
	response, err := c.request(ctx, http.MethodPost, "/v2/"+tool, input)
	if err != nil {
		return nil, err
	}
	var data struct {
		Result json.RawMessage `json:"result"`
	}
	if err := response.Decode(&data); err != nil {
		return nil, err
	}
	response.Result = data.Result
	return response, nil
}

// WhoCalls returns risk, reports and verified business of a number. country may be empty.
func (c *Client) WhoCalls(ctx context.Context, phone, country string) (*Response, error) {
	return c.Call(ctx, "who-calls", BulkInput{Phone: phone, Country: country})
}

// Bulk looks up to 50 numbers. Each item of the result has its own data or error.
func (c *Client) Bulk(ctx context.Context, product string, inputs []BulkInput) (*Response, error) {
	return c.request(ctx, http.MethodPost, "/v1/data/bulk-lookups", map[string]any{"product": product, "inputs": inputs})
}

// Account returns credits and key status. Free.
func (c *Client) Account(ctx context.Context) (*Response, error) {
	return c.request(ctx, http.MethodGet, "/v1/data/account", nil)
}

func (c *Client) request(ctx context.Context, method, path string, input any) (*Response, error) {
	var body []byte
	var key string
	if method == http.MethodPost {
		var err error
		if body, err = json.Marshal(input); err != nil {
			return nil, err
		}
		// The key stays the same in every retry, so a lookup is never charged twice.
		if key, _ = ctx.Value(keyContext{}).(string); key == "" {
			random := make([]byte, 16)
			if _, err := rand.Read(random); err != nil {
				return nil, err
			}
			key = hex.EncodeToString(random)
		}
	}
	for attempt := 0; ; attempt++ {
		wait := 500 * time.Millisecond << attempt
		response, apiErr, err := c.send(ctx, method, path, body, key)
		if err == nil && apiErr == nil {
			return response, nil
		}
		if apiErr != nil {
			err = apiErr
			if apiErr.RetryAfter != nil {
				wait = *apiErr.RetryAfter
			}
			busy := apiErr.Status == http.StatusConflict || apiErr.Status == http.StatusTooManyRequests
			if apiErr.Status < 500 && !(busy && apiErr.RetryAfter != nil) {
				return nil, err
			}
		}
		if attempt >= c.MaxRetries || wait > maxWait || ctx.Err() != nil {
			return nil, err
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
}

func (c *Client) send(ctx context.Context, method, path string, body []byte, key string) (*Response, *Error, error) {
	request, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(c.BaseURL, "/")+path, bytes.NewReader(body))
	if err != nil {
		return nil, nil, err
	}
	request.Header.Set("Authorization", "Bearer "+c.apiKey)
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", "nocall-go/"+version)
	if method == http.MethodPost {
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Idempotency-Key", key)
	}
	answer, err := c.HTTPClient.Do(request)
	if err != nil {
		return nil, nil, err
	}
	defer answer.Body.Close()
	payload, err := io.ReadAll(answer.Body)
	if err != nil {
		return nil, nil, err
	}
	var envelope struct {
		Data  json.RawMessage `json:"data"`
		Meta  Meta            `json:"meta"`
		Error *Error          `json:"error"`
	}
	parseErr := json.Unmarshal(payload, &envelope)
	if answer.StatusCode >= 200 && answer.StatusCode < 300 && parseErr == nil {
		return &Response{Result: envelope.Data, Meta: envelope.Meta}, nil, nil
	}
	apiErr := envelope.Error
	if apiErr == nil {
		apiErr = &Error{Code: "http_error", Message: answer.Status}
	}
	apiErr.Status = answer.StatusCode
	if seconds, err := strconv.Atoi(answer.Header.Get("Retry-After")); err == nil && seconds >= 0 {
		after := time.Duration(seconds) * time.Second
		apiErr.RetryAfter = &after
	}
	return nil, apiErr, nil
}
