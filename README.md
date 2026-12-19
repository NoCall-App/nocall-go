# NoCall Go SDK

Official Go client for the [NoCall API](https://nocall.io): phone number lookup, who is calling, spam call and SMS scam checks, for phone numbers from every country.

> **Status: beta.** Install it from this repository; it is not in a package registry yet.

## Install

Go 1.21 or newer. No dependencies.

```bash
go get github.com/NoCall-App/nocall-go@main
```

## Use

Create an API key in [your NoCall account](https://nocall.io/en/account#api) and set it as `NOCALL_API_KEY` on your server. Never put it in an app, a web page or a repository.

```go
package main

import (
	"context"
	"fmt"
	"log"

	nocall "github.com/NoCall-App/nocall-go"
)

func main() {
	client, err := nocall.New("") // reads NOCALL_API_KEY
	if err != nil {
		log.Fatal(err)
	}
	response, err := client.WhoCalls(context.Background(), "+12025550123", "US")
	if err != nil {
		log.Fatal(err)
	}
	var result struct {
		Found       bool `json:"found"`
		ReportCount int  `json:"reportCount"`
	}
	if err := response.Decode(&result); err != nil {
		log.Fatal(err)
	}
	fmt.Println(result.Found, result.ReportCount, response.Meta.UnitsCharged)
}
```

Every tool of the API works the same way: pass its name and its input.

```go
client.Call(ctx, "sms-check", map[string]any{"message": "Your parcel is held. Pay at https://example.invalid", "language": "en", "country": "GB"})
client.Call(ctx, "link-check", map[string]any{"url": "https://example.com/login", "country": "US"})
client.Bulk(ctx, "phone-risk", []nocall.BulkInput{{Phone: "+12025550123"}, {Phone: "+34600111222"}})
client.Account(ctx) // credits left, free
```

The [API reference](https://github.com/NoCall-App/nocall-docs/blob/main/docs/api/api.md) lists all the tools, their input and their result. Missing data does not prove that a number is safe.

## Errors

```go
var apiErr *nocall.Error
if errors.As(err, &apiErr) {
	log.Println(apiErr.Status, apiErr.Code, apiErr.Message, apiErr.RequestID)
}
```

## Credits and retries

A lookup costs 1 credit. Invalid input and errors are free.

Network problems, server errors and short waits asked by the API are retried, 2 times at most. Each lookup carries one idempotency key and every retry reuses it, so it is not charged twice. An exhausted quota is never retried.

Change the timeout, the retries or the address with the `BaseURL`, `HTTPClient` and `MaxRetries` fields of the client.

## Links

- Guides and API reference: [NoCall-App/nocall-docs](https://github.com/NoCall-App/nocall-docs)
- OpenAPI: [api.nocall.io/v2/openapi.json](https://api.nocall.io/v2/openapi.json)
- Support: [support@nocall.io](mailto:support@nocall.io)

## License

[MIT](LICENSE) © Byteguard Sociedad Limitada
