package farazsms

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNewValidation(t *testing.T) {
	t.Parallel()

	_, err := New("", "+983000505")
	require.Error(t, err)

	_, err = New("test-key", "")
	require.Error(t, err)

	svc, err := New("test-key", "+983000505")
	require.NoError(t, err)
	require.Equal(t, DefaultBaseURL, svc.baseURL)
	require.Equal(t, DefaultNumberFormat, svc.numberFormat)
}

func TestSendSimpleSuccess(t *testing.T) {
	t.Parallel()

	var gotPath string
	var gotAPIKey string
	var gotPayload simpleRequest

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAPIKey = r.Header.Get("Api-Key")
		require.Equal(t, http.MethodPost, r.Method)
		require.Equal(t, "application/json", r.Header.Get("Content-Type"))

		err := json.NewDecoder(r.Body).Decode(&gotPayload)
		require.NoError(t, err)

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"meta":{"status":true,"message":"ok"},"data":{"message_outbox_ids":[101]}}`))
	}))
	defer srv.Close()

	svc, err := New("secret-api-key", "+983000505")
	require.NoError(t, err)
	svc.SetBaseURL(srv.URL)
	svc.SetHTTPClient(srv.Client())
	svc.AddReceivers("+989120000001", "+989120000002")

	err = svc.Send(context.Background(), "Alert", "Disk usage at 95%")
	require.NoError(t, err)

	require.Equal(t, SimplePath, gotPath)
	require.Equal(t, "secret-api-key", gotAPIKey)
	require.Equal(t, "+983000505", gotPayload.LineNumber)
	require.Equal(t, "Alert\nDisk usage at 95%", gotPayload.Text)
	require.Equal(t, []string{"+989120000001", "+989120000002"}, gotPayload.Recipients)
	require.Equal(t, "english", gotPayload.NumberFormat)
}

func TestSendPatternSuccess(t *testing.T) {
	t.Parallel()

	var payloads []patternRequest

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, PatternPath, r.URL.Path)
		require.Equal(t, "pattern-key", r.Header.Get("Api-Key"))

		var p patternRequest
		require.NoError(t, json.NewDecoder(r.Body).Decode(&p))
		payloads = append(payloads, p)

		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"meta":{"status":true,"message":"ok"}}`))
	}))
	defer srv.Close()

	svc, err := New("pattern-key", "+983000505")
	require.NoError(t, err)
	svc.SetBaseURL(srv.URL)
	svc.SetHTTPClient(srv.Client())
	svc.SetPattern("otp-template-1", "verification_code")
	svc.AddReceivers("+989120000001", "+989120000002")

	err = svc.Send(context.Background(), "", "482910")
	require.NoError(t, err)

	require.Len(t, payloads, 2)
	require.Equal(t, "otp-template-1", payloads[0].Code)
	require.Equal(t, map[string]string{"verification_code": "482910"}, payloads[0].Attributes)
	require.Equal(t, "+989120000001", payloads[0].Recipient)
	require.Equal(t, "+983000505", payloads[0].LineNumber)
	require.Equal(t, "+989120000002", payloads[1].Recipient)
}

func TestSendValidationErrors(t *testing.T) {
	t.Parallel()

	svc, err := New("key", "+983000505")
	require.NoError(t, err)

	err = svc.Send(context.Background(), "Alert", "Hello")
	require.ErrorContains(t, err, "no receivers")

	svc.AddReceivers("+989120000001")
	err = svc.Send(context.Background(), "  ", "   ")
	require.ErrorContains(t, err, "message text is empty")
}

func TestSendHTTPErrors(t *testing.T) {
	t.Parallel()

	for _, status := range []int{http.StatusUnauthorized, http.StatusUnprocessableEntity, http.StatusInternalServerError} {
		status := status
		t.Run(http.StatusText(status), func(t *testing.T) {
			t.Parallel()

			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(status)
				_, _ = w.Write([]byte(`{"meta":{"status":false,"message":"request failed"}}`))
			}))
			defer srv.Close()

			svc, err := New("bad-key", "+983000505")
			require.NoError(t, err)
			svc.SetBaseURL(srv.URL)
			svc.SetHTTPClient(srv.Client())
			svc.AddReceivers("+989120000001")

			err = svc.Send(context.Background(), "Test", "Body")
			require.Error(t, err)
		})
	}
}

func TestSendAPIMetaFailure(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"meta":{"status":false,"message":"invalid pattern code"}}`))
	}))
	defer srv.Close()

	svc, err := New("key", "+983000505")
	require.NoError(t, err)
	svc.SetBaseURL(srv.URL)
	svc.SetHTTPClient(srv.Client())
	svc.AddReceivers("+989120000001")

	err = svc.Send(context.Background(), "Alert", "Body")
	require.ErrorContains(t, err, "invalid pattern code")
}

func TestSendContextCancelled(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	svc, err := New("key", "+983000505")
	require.NoError(t, err)
	svc.SetBaseURL(srv.URL)
	svc.SetHTTPClient(srv.Client())
	svc.AddReceivers("+989120000001")

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err = svc.Send(ctx, "Alert", "Body")
	require.Error(t, err)
}
