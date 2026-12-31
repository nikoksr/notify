# WAYVZ

[![go.dev reference](https://img.shields.io/badge/go.dev-reference-007d9c?logo=go&logoColor=white&style=flat)](https://pkg.go.dev/github.com/nikoksr/notify/service/wayvz)

[WAYVZ](https://api.wayvzgroup.com) is a global SMS API with direct carrier routes. This service sends SMS messages through the WAYVZ [SMS API](https://api.wayvzgroup.com/docs).

## Prerequisites

To use the WAYVZ notification service, you will need:

- A WAYVZ API key. [Sign up](https://api.wayvzgroup.com/signup) to get one. Keys starting with `sk_test_` are free sandbox keys: requests work exactly like live, but nothing is delivered and nothing is charged. Keys starting with `sk_live_` send real messages.
- A sender ID: up to 11 letters or digits, or a number of up to 15 digits. It must be registered for the destination country.

## Usage

```go
package main

import (
	"context"
	"log"

	"github.com/nikoksr/notify"
	"github.com/nikoksr/notify/service/wayvz"
)

func main() {
	wayvzSvc := wayvz.New("your-api-key", "MyBrand")

	wayvzSvc.AddReceivers("+971501234567")

	notifier := notify.New()
	notifier.UseServices(wayvzSvc)

	if err := notifier.Send(context.Background(), "subject", "message"); err != nil {
		log.Fatalf("notifier.Send() failed: %s", err.Error())
	}

	log.Println("notification sent")
}
```

The subject and the message are joined with a newline and sent as one SMS to every receiver. If the API accepts the request but rejects some phone numbers, `Send` returns an error that names them.

## Options

### Custom HTTP client

To configure timeouts, proxies, or a custom transport, provide your own HTTP client with `WithHTTPClient`:

```go
import (
	"net/http"
	"time"

	"github.com/nikoksr/notify/service/wayvz"
)

httpClient := &http.Client{Timeout: 10 * time.Second}

wayvzSvc := wayvz.New(
	"your-api-key",
	"MyBrand",
	wayvz.WithHTTPClient(httpClient),
)
```

### Custom host

To point the client at a different endpoint, for example in tests, use `WithHost`:

```go
wayvzSvc := wayvz.New(
	"your-api-key",
	"MyBrand",
	wayvz.WithHost("https://example.test"),
)
```
