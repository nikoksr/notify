// Package wayvz provides a notify.Notifier implementation that sends SMS messages through the WAYVZ SMS API, a global
// SMS API with direct carrier routes.
package wayvz

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

const (
	defaultHost  = "https://api.wayvzgroup.com"
	messagesPath = "/v1/messages"

	statusRejected = "REJECTED"
)

// httpDoer is the subset of *http.Client used by WAYVZ. It allows callers
// to inject a custom client (see WithHTTPClient) and simplifies testing.
type httpDoer interface {
	Do(req *http.Request) (*http.Response, error)
}

// WAYVZ holds the data required to communicate with the WAYVZ SMS API.
type WAYVZ struct {
	apiKey    string
	host      string
	client    httpDoer
	sender    string
	receivers []destination
}

type destination struct {
	To string `json:"to"`
}

type content struct {
	Text string `json:"text"`
}

type outboundMessage struct {
	Sender       string        `json:"sender"`
	Destinations []destination `json:"destinations"`
	Content      content       `json:"content"`
}

type payload struct {
	Messages []outboundMessage `json:"messages"`
}

type messageStatus struct {
	GroupName string `json:"groupName"`
	Name      string `json:"name"`
}

type messageError struct {
	Code        string `json:"code"`
	Description string `json:"description"`
}

type messageResult struct {
	To     string        `json:"to"`
	Status messageStatus `json:"status"`
	Error  *messageError `json:"error"`
}

type sendResponse struct {
	Messages []messageResult `json:"messages"`
}

type errorResponse struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// New returns a new instance of a WAYVZ notification service.
// The sender is the sender ID shown to recipients: up to 11 letters or digits, or a number of up to 15 digits.
// You will need a WAYVZ API key, which you get when you sign up at https://api.wayvzgroup.com/signup.
// See https://api.wayvzgroup.com/docs for the full API documentation.
func New(apiKey, sender string, opts ...Option) *WAYVZ {
	w := &WAYVZ{
		apiKey:    apiKey,
		host:      defaultHost,
		client:    http.DefaultClient,
		sender:    sender,
		receivers: []destination{},
	}

	for _, opt := range opts {
		opt(w)
	}

	return w
}

// AddReceivers takes phone numbers in international format (for example +971501234567) and adds them to the internal
// list. The Send method will send a given message to all those phone numbers.
func (w *WAYVZ) AddReceivers(phoneNumbers ...string) {
	for _, phoneNumber := range phoneNumbers {
		w.receivers = append(w.receivers, destination{To: phoneNumber})
	}
}

// Send takes a message subject and a message body and sends them as one SMS to all previously set phone numbers.
// The subject and the body are joined with a newline. If the API accepts the request but rejects some of the phone
// numbers, an error naming those numbers is returned.
func (w WAYVZ) Send(ctx context.Context, subject, message string) error {
	body := payload{
		Messages: []outboundMessage{
			{
				Sender:       w.sender,
				Destinations: w.receivers,
				Content:      content{Text: subject + "\n" + message},
			},
		},
	}

	data, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("marshal message: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.host+messagesPath, bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+w.apiKey)

	resp, err := w.client.Do(req)
	if err != nil {
		return fmt.Errorf("send message: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		var apiErr errorResponse
		if json.Unmarshal(respBody, &apiErr) == nil && apiErr.Error.Code != "" {
			return fmt.Errorf(
				"the WAYVZ endpoint returned status %d: %s: %s",
				resp.StatusCode,
				apiErr.Error.Code,
				apiErr.Error.Message,
			)
		}

		return fmt.Errorf("the WAYVZ endpoint returned status %d: %s", resp.StatusCode, string(respBody))
	}

	var result sendResponse
	if err = json.Unmarshal(respBody, &result); err != nil {
		return fmt.Errorf("decode response: %w", err)
	}

	return rejectedError(result.Messages)
}

// rejectedError returns an error describing every message the API rejected, or nil if none were rejected.
func rejectedError(messages []messageResult) error {
	var rejected []string

	for _, m := range messages {
		if m.Status.GroupName != statusRejected {
			continue
		}

		reason := m.Status.Name
		if m.Error != nil && m.Error.Description != "" {
			reason = m.Error.Description
		}

		rejected = append(rejected, fmt.Sprintf("%s (%s)", m.To, reason))
	}

	if len(rejected) == 0 {
		return nil
	}

	return fmt.Errorf("the WAYVZ API rejected %d message(s): %s", len(rejected), strings.Join(rejected, ", "))
}
