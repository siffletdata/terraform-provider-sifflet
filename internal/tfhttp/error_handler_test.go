package tfhttp

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/hashicorp/go-retryablehttp"
)

func testClient(t *testing.T) *http.Client {
	t.Helper()
	c := retryablehttp.NewClient()
	c.RetryMax = 2
	c.RetryWaitMin = time.Millisecond
	c.RetryWaitMax = time.Millisecond
	return newTerraformHttpClient(context.Background(), "1.9.2", "test", c)
}

// When the API keeps returning a retried status code, the last response is returned with its body,
// so that the caller can report the status code and the error of the API.
func TestRetriesGiveUpReturnLastResponse(t *testing.T) {
	const problem = `{"title":"Internal Server Error","status":500,"detail":"Unexpected Error. The Sifflet Team has been informed of the issue"}`
	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(problem))
	}))
	defer server.Close()

	resp, err := testClient(t).Post(server.URL+"/api/v2/sources/test-connection", "application/json", strings.NewReader(`{"name":"source"}`))
	if err != nil {
		t.Fatalf("expected the last response, got error: %s", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if got := attempts.Load(); got != 3 {
		t.Errorf("expected 3 attempts, got %d", got)
	}
	if resp.StatusCode != http.StatusInternalServerError {
		t.Errorf("expected status code 500, got %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("could not read the body of the last response: %s", err)
	}
	if string(body) != problem {
		t.Errorf("expected body %q, got %q", problem, body)
	}
}

// On network errors, the error of the last attempt is reported.
func TestRetriesGiveUpReportLastError(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	url := "http://" + listener.Addr().String()
	_ = listener.Close() // nothing listens anymore: connections are refused

	resp, err := testClient(t).Get(url)
	if err == nil {
		_ = resp.Body.Close()
		t.Fatal("expected an error")
	}
	var opErr *net.OpError
	if !errors.As(err, &opErr) {
		t.Errorf("expected the error to wrap the network error of the last attempt, got: %s", err)
	}
	if !strings.Contains(err.Error(), "giving up after 3 attempt(s)") {
		t.Errorf("expected the error to report the number of attempts, got: %s", err)
	}
}
