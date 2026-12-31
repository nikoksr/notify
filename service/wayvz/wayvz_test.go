package wayvz

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNew(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		opts     []Option
		wantHost string
	}{
		{
			name:     "defaults",
			opts:     nil,
			wantHost: defaultHost,
		},
		{
			name:     "with custom host",
			opts:     []Option{WithHost("https://example.test")},
			wantHost: "https://example.test",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			w := New("sk_test_key", "MyBrand", tt.opts...)

			assert.Equal(t, "sk_test_key", w.apiKey)
			assert.Equal(t, "MyBrand", w.sender)
			assert.Equal(t, tt.wantHost, w.host)
			assert.Empty(t, w.receivers)
		})
	}
}

func TestWithHTTPClient(t *testing.T) {
	t.Parallel()

	t.Run("custom client is used", func(t *testing.T) {
		t.Parallel()

		client := &http.Client{}
		w := New("sk_test_key", "MyBrand", WithHTTPClient(client))

		assert.Same(t, client, w.client)
	})

	t.Run("nil client is ignored", func(t *testing.T) {
		t.Parallel()

		w := New("sk_test_key", "MyBrand", WithHTTPClient(nil))

		assert.Same(t, http.DefaultClient, w.client)
	})
}

func TestWAYVZ_AddReceivers(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		calls [][]string
		want  []string
	}{
		{
			name:  "single call single number",
			calls: [][]string{{"+971501234567"}},
			want:  []string{"+971501234567"},
		},
		{
			name:  "single call multiple numbers",
			calls: [][]string{{"+971501234567", "+27821234567"}},
			want:  []string{"+971501234567", "+27821234567"},
		},
		{
			name:  "multiple calls accumulate",
			calls: [][]string{{"+971501234567"}, {"+27821234567", "+9613123456"}},
			want:  []string{"+971501234567", "+27821234567", "+9613123456"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			w := New("sk_test_key", "MyBrand")
			for _, call := range tt.calls {
				w.AddReceivers(call...)
			}

			require.Len(t, w.receivers, len(tt.want))
			for i, want := range tt.want {
				assert.Equal(t, want, w.receivers[i].To)
			}
		})
	}
}

func TestWAYVZ_Send(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		receivers   []string
		statusCode  int
		respBody    string
		wantErr     bool
		wantErrText []string
		assertBody  func(t *testing.T, p payload)
	}{
		{
			name:       "single receiver",
			receivers:  []string{"+971501234567"},
			statusCode: http.StatusAccepted,
			respBody:   `{"bulkId":"b1","messages":[{"to":"+971501234567","status":{"groupName":"PENDING"}}]}`,
			assertBody: func(t *testing.T, p payload) {
				t.Helper()
				require.Len(t, p.Messages, 1)
				assert.Equal(t, "MyBrand", p.Messages[0].Sender)
				require.Len(t, p.Messages[0].Destinations, 1)
				assert.Equal(t, "+971501234567", p.Messages[0].Destinations[0].To)
				assert.Equal(t, "subject\nhello", p.Messages[0].Content.Text)
			},
		},
		{
			name:       "multiple receivers share one message",
			receivers:  []string{"+971501234567", "+27821234567"},
			statusCode: http.StatusAccepted,
			respBody: `{"messages":[{"to":"+971501234567","status":{"groupName":"PENDING"}},` +
				`{"to":"+27821234567","status":{"groupName":"PENDING"}}]}`,
			assertBody: func(t *testing.T, p payload) {
				t.Helper()
				require.Len(t, p.Messages, 1)
				require.Len(t, p.Messages[0].Destinations, 2)
				assert.Equal(t, "+971501234567", p.Messages[0].Destinations[0].To)
				assert.Equal(t, "+27821234567", p.Messages[0].Destinations[1].To)
			},
		},
		{
			name:       "rejected destination returns error",
			receivers:  []string{"+971501234567", "123"},
			statusCode: http.StatusAccepted,
			respBody: `{"messages":[{"to":"+971501234567","status":{"groupName":"PENDING"}},` +
				`{"to":"123","status":{"groupName":"REJECTED","name":"REJECTED_DESTINATION"},` +
				`"error":{"code":"INVALID_DESTINATION","description":"Invalid destination address"}}]}`,
			wantErr:     true,
			wantErrText: []string{"rejected 1 message(s)", "123 (Invalid destination address)"},
		},
		{
			name:        "error status returns API error",
			receivers:   []string{"+971501234567"},
			statusCode:  http.StatusUnauthorized,
			respBody:    `{"error":{"code":"invalid_api_key","message":"The API key is not valid."}}`,
			wantErr:     true,
			wantErrText: []string{"401", "invalid_api_key", "The API key is not valid."},
		},
		{
			name:        "error status without JSON body",
			receivers:   []string{"+971501234567"},
			statusCode:  http.StatusServiceUnavailable,
			respBody:    `unavailable`,
			wantErr:     true,
			wantErrText: []string{"503", "unavailable"},
		},
		{
			name:        "invalid response body returns error",
			receivers:   []string{"+971501234567"},
			statusCode:  http.StatusAccepted,
			respBody:    `not json`,
			wantErr:     true,
			wantErrText: []string{"decode response"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var got payload
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, http.MethodPost, r.Method)
				assert.Equal(t, messagesPath, r.URL.Path)
				assert.Equal(t, "Bearer sk_test_key", r.Header.Get("Authorization"))
				assert.Equal(t, "application/json", r.Header.Get("Content-Type"))

				b, err := io.ReadAll(r.Body)
				assert.NoError(t, err)
				assert.NoError(t, json.Unmarshal(b, &got))

				w.WriteHeader(tt.statusCode)
				if tt.respBody != "" {
					_, _ = w.Write([]byte(tt.respBody))
				}
			}))
			defer server.Close()

			w := New("sk_test_key", "MyBrand", WithHost(server.URL))
			w.AddReceivers(tt.receivers...)

			err := w.Send(context.Background(), "subject", "hello")

			if tt.wantErr {
				require.Error(t, err)
				for _, text := range tt.wantErrText {
					assert.Contains(t, err.Error(), text)
				}
				return
			}

			require.NoError(t, err)
			if tt.assertBody != nil {
				tt.assertBody(t, got)
			}
		})
	}
}
