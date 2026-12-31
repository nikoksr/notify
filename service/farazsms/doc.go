/*
Package farazsms provides a service for sending SMS and OTP notifications via Faraz SMS
(https://farazsms.com) using the official REST API (https://docs.farazsms.com).

Usage:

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

		// Tell our notifier to use the Faraz SMS service.
		notify.UseServices(svc)

		// Send a test message.
		_ = notify.Send(
			context.Background(),
			"Alert",
			"Server CPU usage exceeded 90%",
		)
	}
*/
package farazsms
