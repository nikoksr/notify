package farazsms

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	// DefaultBaseURL is the official Faraz SMS REST API base URL.
	DefaultBaseURL = "https://api.farazsms.com"

	// SimplePath is the endpoint path for standard SMS delivery.
	SimplePath = "/ws/v1/sms/simple"

	// PatternPath is the endpoint path for template/pattern-based OTP and transactional SMS.
	PatternPath = "/ws/v1/sms/pattern"

	// DefaultNumberFormat is the default digit formatting mode for simple SMS messages.
	DefaultNumberFormat = "english"
)

func defaultHTTPClient() *http.Client {
	return &http.Client{
		Timeout: 10 * time.Second,
	}
}

// Service encapsulates the Faraz SMS notification service configuration and receivers.
type Service struct {
	apiKey       string
	lineNumber   string
	baseURL      string
	numberFormat string
	patternCode  string
	patternKey   string
	receivers    []string
	client       *http.Client
}

// New returns a new instance of the Faraz SMS notification service.
// apiKey is your Faraz SMS API key (sent via the Api-Key header) and lineNumber is the sender line (e.g. "+983000505").
func New(apiKey, lineNumber string) (*Service, error) {
	apiKey = strings.TrimSpace(apiKey)
	lineNumber = strings.TrimSpace(lineNumber)

	if apiKey == "" {
		return nil, errors.New("farazsms: api key is required")
	}
	if lineNumber == "" {
		return nil, errors.New("farazsms: line number is required")
	}

	return &Service{
		apiKey:       apiKey,
		lineNumber:   lineNumber,
		baseURL:      DefaultBaseURL,
		numberFormat: DefaultNumberFormat,
		receivers:    make([]string, 0),
		client:       defaultHTTPClient(),
	}, nil
}

// AddReceivers appends recipient phone numbers to the service.
func (s *Service) AddReceivers(phoneNumbers ...string) {
	for _, num := range phoneNumbers {
		num = strings.TrimSpace(num)
		if num != "" {
			s.receivers = append(s.receivers, num)
		}
	}
}

// SetBaseURL overrides the default Faraz SMS API base URL (https://api.farazsms.com).
func (s *Service) SetBaseURL(baseURL string) {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL != "" {
		s.baseURL = baseURL
	}
}

// SetHTTPClient overrides the default HTTP client used for API requests.
func (s *Service) SetHTTPClient(client *http.Client) {
	if client != nil {
		s.client = client
	}
}

// SetNumberFormat sets the number_format field for simple SMS requests (e.g. "english" or "persian").
func (s *Service) SetNumberFormat(format string) {
	format = strings.TrimSpace(format)
	if format != "" {
		s.numberFormat = format
	}
}

// SetPattern configures pattern/template-based SMS delivery via POST /ws/v1/sms/pattern.
// When code is non-empty, Send dispatches the message as the attribute value under attributeKey
// (defaults to "code" if attributeKey is empty).
func (s *Service) SetPattern(code, attributeKey string) {
	s.patternCode = strings.TrimSpace(code)
	attributeKey = strings.TrimSpace(attributeKey)
	if attributeKey == "" {
		attributeKey = "code"
	}
	s.patternKey = attributeKey
}

type simpleRequest struct {
	LineNumber   string   `json:"line_number"`
	Text         string   `json:"text"`
	Recipients   []string `json:"recipients"`
	NumberFormat string   `json:"number_format,omitempty"`
}

type patternRequest struct {
	Code       string            `json:"code"`
	Attributes map[string]string `json:"attributes"`
	Recipient  string            `json:"recipient"`
	LineNumber string            `json:"line_number"`
}

type apiResponse struct {
	Meta struct {
		Status  *bool  `json:"status"`
		Message string `json:"message"`
	} `json:"meta"`
}

func formatText(subject, message string) string {
	subject = strings.TrimSpace(subject)
	message = strings.TrimSpace(message)

	switch {
	case subject != "" && message != "":
		return subject + "\n" + message
	case subject != "":
		return subject
	default:
		return message
	}
}

// Send sends an SMS notification to all configured receivers via the Faraz SMS REST API.
func (s *Service) Send(ctx context.Context, subject, message string) error {
	if len(s.receivers) == 0 {
		return errors.New("farazsms: no receivers configured")
	}

	text := formatText(subject, message)
	if text == "" {
		return errors.New("farazsms: message text is empty")
	}

	if s.patternCode != "" {
		return s.sendPattern(ctx, text)
	}

	return s.sendSimple(ctx, text)
}

func (s *Service) sendSimple(ctx context.Context, text string) error {
	payload := simpleRequest{
		LineNumber:   s.lineNumber,
		Text:         text,
		Recipients:   s.receivers,
		NumberFormat: s.numberFormat,
	}

	return s.doPost(ctx, SimplePath, payload)
}

func (s *Service) sendPattern(ctx context.Context, text string) error {
	key := s.patternKey
	if key == "" {
		key = "code"
	}

	for _, recipient := range s.receivers {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		payload := patternRequest{
			Code:       s.patternCode,
			Attributes: map[string]string{key: text},
			Recipient:  recipient,
			LineNumber: s.lineNumber,
		}

		if err := s.doPost(ctx, PatternPath, payload); err != nil {
			return fmt.Errorf("send pattern sms to %q: %w", recipient, err)
		}
	}

	return nil
}

func (s *Service) doPost(ctx context.Context, path string, payload any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("farazsms: marshal request: %w", err)
	}

	endpoint := s.baseURL + path
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("farazsms: create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Api-Key", s.apiKey)

	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("farazsms: send request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("farazsms: read response: %w", err)
	}

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("farazsms: unexpected status %d: %s", resp.StatusCode, strings.TrimSpace(string(respBody)))
	}

	if len(respBody) > 0 {
		var parsed apiResponse
		if err := json.Unmarshal(respBody, &parsed); err == nil {
			if parsed.Meta.Status != nil && !*parsed.Meta.Status {
				msg := parsed.Meta.Message
				if msg == "" {
					msg = strings.TrimSpace(string(respBody))
				}
				return fmt.Errorf("farazsms: api error: %s", msg)
			}
		}
	}

	return nil
}
