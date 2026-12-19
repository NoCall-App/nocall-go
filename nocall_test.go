package nocall

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type answer struct {
	status     int
	retryAfter string
	body       string
}

type seen struct{ line, auth, key, body string }

const ok = `{"data":{"tool":"who-calls","result":{"found":true}},"meta":{"requestId":"r1","unitsCharged":1}}`

func setup(t *testing.T, answers ...answer) (*Client, *[]seen) {
	t.Helper()
	requests := &[]seen{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		*requests = append(*requests, seen{r.Method + " " + r.URL.Path, r.Header.Get("Authorization"), r.Header.Get("Idempotency-Key"), string(body)})
		next := answers[len(*requests)-1]
		if next.retryAfter != "" {
			w.Header().Set("Retry-After", next.retryAfter)
		}
		w.WriteHeader(next.status)
		_, _ = io.WriteString(w, next.body)
	}))
	t.Cleanup(server.Close)
	client, err := New("test-key")
	if err != nil {
		t.Fatal(err)
	}
	client.BaseURL = server.URL
	return client, requests
}

func TestWhoCalls(t *testing.T) {
	client, requests := setup(t, answer{200, "", ok})
	response, err := client.WhoCalls(context.Background(), "+12025550123", "US")
	if err != nil {
		t.Fatal(err)
	}
	var result struct{ Found bool }
	if err := response.Decode(&result); err != nil || !result.Found || response.Meta.UnitsCharged != 1 {
		t.Fatalf("got %s %+v %v", response.Result, response.Meta, err)
	}
	got := (*requests)[0]
	if got.line != "POST /v2/who-calls" || got.auth != "Bearer test-key" || got.body != `{"phone":"+12025550123","country":"US"}` {
		t.Fatalf("got %+v", got)
	}
}

func TestRetryKeepsIdempotencyKey(t *testing.T) {
	client, requests := setup(t, answer{503, "0", `{"error":{"code":"tool_warming"}}`}, answer{200, "", ok})
	if _, err := client.WhoCalls(context.Background(), "+12025550123", ""); err != nil {
		t.Fatal(err)
	}
	if r := *requests; len(r) != 2 || len(r[0].key) < 8 || r[0].key != r[1].key {
		t.Fatalf("got %+v", r)
	}
}

func TestNoRetry(t *testing.T) {
	client, requests := setup(t,
		answer{422, "", `{"error":{"code":"invalid_phone","message":"Bad phone","requestId":"r2"}}`},
		answer{429, "90000", `{"error":{"code":"quota_exceeded"}}`})
	var apiErr *Error
	if _, err := client.WhoCalls(context.Background(), "x", ""); !errors.As(err, &apiErr) || apiErr.Status != 422 || apiErr.Code != "invalid_phone" || apiErr.RequestID != "r2" {
		t.Fatalf("got %v", err)
	}
	if _, err := client.WhoCalls(context.Background(), "x", ""); !errors.As(err, &apiErr) || apiErr.RetryAfter == nil || *apiErr.RetryAfter != 90000*time.Second {
		t.Fatalf("got %v", err)
	}
	if len(*requests) != 2 {
		t.Fatalf("%d requests", len(*requests))
	}
}

func TestBulkAccountAndToolNames(t *testing.T) {
	client, requests := setup(t, answer{200, "", `{"data":{"items":[]},"meta":{}}`}, answer{200, "", `{"data":{"key":{}},"meta":{}}`})
	ctx := WithIdempotencyKey(context.Background(), "my-own-key")
	bulk, err := client.Bulk(ctx, "phone-risk", []BulkInput{{Phone: "+12025550123"}})
	if err != nil || string(bulk.Result) != `{"items":[]}` || (*requests)[0].key != "my-own-key" {
		t.Fatalf("got %v %v", bulk, err)
	}
	if _, err := client.Account(ctx); err != nil || (*requests)[1].line != "GET /v1/data/account" {
		t.Fatalf("got %v %+v", err, *requests)
	}
	if _, err := client.Call(ctx, "../v1/data/account", nil); err == nil {
		t.Fatal("accepted an invalid tool")
	}
}
