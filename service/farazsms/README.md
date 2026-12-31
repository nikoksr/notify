# Faraz SMS

Send SMS and pattern-based OTP notifications via [Faraz SMS](https://farazsms.com) using the official REST API ([docs.farazsms.com](https://docs.farazsms.com)).

## Usage

```go
package main

import (
	"context"
	"log"

	"github.com/nikoksr/notify"
	"github.com/nikoksr/notify/service/farazsms"
)

func main() {
	svc, err := farazsms.New("your-api-key", "+983000505")
	if err != nil {
		log.Fatalf("farazsms.New() failed: %s", err.Error())
	}

	svc.AddReceivers("+989120000000")

	// Optional: send using a registered Faraz SMS OTP/transactional pattern
	// svc.SetPattern("your-pattern-code", "code")

	notify.UseServices(svc)

	err = notify.Send(
		context.Background(),
		"Alert",
		"Server CPU usage exceeded 90%",
	)
	if err != nil {
		log.Fatalf("notify.Send() failed: %s", err.Error())
	}
}
```
