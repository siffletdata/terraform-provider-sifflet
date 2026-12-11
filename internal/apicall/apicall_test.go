package apicall

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
)

type payload struct {
	Name string `json:"name"`
}

// serve starts a test server answering every request with status and body, and returns a call
// performing a GET against it.
func serve(t *testing.T, status int, body string) func() (*http.Response, error) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	return func() (*http.Response, error) {
		req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL, nil)
		if err != nil {
			return nil, err
		}
		return srv.Client().Do(req)
	}
}

func singleError(t *testing.T, diags diag.Diagnostics) diag.Diagnostic {
	t.Helper()
	if len(diags) != 1 || !diags.HasError() {
		t.Fatalf("expected exactly one error diagnostic, got %d: %v", len(diags), diags)
	}
	if got := diags[0].Summary(); got != "Unable to do the thing" {
		t.Errorf("summary: got %q", got)
	}
	return diags[0]
}

func TestDo(t *testing.T) {
	ctx := context.Background()
	const summary = "Unable to do the thing"

	t.Run("success", func(t *testing.T) {
		got, status, diags := Do[payload](ctx, summary, serve(t, http.StatusOK, `{"name": "alice"}`))
		if diags.HasError() {
			t.Fatalf("unexpected diagnostics: %v", diags)
		}
		if status != http.StatusOK {
			t.Errorf("status: got %d", status)
		}
		if got.Name != "alice" {
			t.Errorf("decoded value: got %+v", got)
		}
	})

	t.Run("success with 201 Created", func(t *testing.T) {
		got, status, diags := Do[payload](ctx, summary, serve(t, http.StatusCreated, `{"name": "bob"}`))
		if diags.HasError() {
			t.Fatalf("unexpected diagnostics: %v", diags)
		}
		if status != http.StatusCreated || got.Name != "bob" {
			t.Errorf("got status %d, value %+v", status, got)
		}
	})

	t.Run("204 No Content is an error, as there is nothing to decode", func(t *testing.T) {
		_, status, diags := Do[payload](ctx, summary, serve(t, http.StatusNoContent, ""))
		if status != http.StatusNoContent {
			t.Errorf("status: got %d", status)
		}
		d := singleError(t, diags)
		if !strings.HasPrefix(d.Detail(), "Could not decode the API response (HTTP status code 204)") {
			t.Errorf("detail: got %q", d.Detail())
		}
	})

	t.Run("wrong status with a Problem body", func(t *testing.T) {
		got, status, diags := Do[payload](ctx, summary,
			serve(t, http.StatusBadRequest, `{"title": "Bad Request", "detail": "name must not be blank"}`))
		if status != http.StatusBadRequest {
			t.Errorf("status: got %d", status)
		}
		if got != (payload{}) {
			t.Errorf("expected the zero value, got %+v", got)
		}
		d := singleError(t, diags)
		if want := "HTTP status code: 400 (Bad Request). Details: name must not be blank."; d.Detail() != want {
			t.Errorf("detail: got %q, want %q", d.Detail(), want)
		}
	})

	t.Run("wrong status with a non-JSON body", func(t *testing.T) {
		_, status, diags := Do[payload](ctx, summary, serve(t, http.StatusInternalServerError, `<html>oops</html>`))
		if status != http.StatusInternalServerError {
			t.Errorf("status: got %d", status)
		}
		d := singleError(t, diags)
		if want := "HTTP status code: 500 (Internal Server Error)"; d.Detail() != want {
			t.Errorf("detail: got %q, want %q", d.Detail(), want)
		}
	})

	t.Run("not found is reported with its status", func(t *testing.T) {
		_, status, diags := Do[payload](ctx, summary, serve(t, http.StatusNotFound, `{"title": "Not Found"}`))
		if status != http.StatusNotFound {
			t.Errorf("status: got %d", status)
		}
		singleError(t, diags)
	})

	t.Run("transport error", func(t *testing.T) {
		_, status, diags := Do[payload](ctx, summary, func() (*http.Response, error) {
			return nil, errors.New("connection refused")
		})
		if status != 0 {
			t.Errorf("status: got %d, want 0", status)
		}
		d := singleError(t, diags)
		if d.Detail() != "connection refused" {
			t.Errorf("detail: got %q", d.Detail())
		}
	})

	t.Run("response returned along with an error is closed", func(t *testing.T) {
		body := &trackingBody{Reader: strings.NewReader("")}
		_, status, diags := Do[payload](ctx, summary, func() (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusFound, Body: body}, errors.New("stopped after 10 redirects")
		})
		if status != 0 {
			t.Errorf("status: got %d, want 0", status)
		}
		singleError(t, diags)
		if !body.closed {
			t.Error("response body was not closed")
		}
	})

	t.Run("decode error", func(t *testing.T) {
		_, status, diags := Do[payload](ctx, summary, serve(t, http.StatusOK, `{"name": 42}`))
		if status != http.StatusOK {
			t.Errorf("status: got %d", status)
		}
		d := singleError(t, diags)
		if !strings.HasPrefix(d.Detail(), "Could not decode the API response (HTTP status code 200)") {
			t.Errorf("detail: got %q", d.Detail())
		}
	})

	t.Run("body over the size cap", func(t *testing.T) {
		big := `{"name": "` + strings.Repeat("a", maxBodySize) + `"}`
		_, _, diags := Do[payload](ctx, summary, serve(t, http.StatusOK, big))
		d := singleError(t, diags)
		if !strings.Contains(d.Detail(), "exceeds") {
			t.Errorf("detail: got %q", d.Detail())
		}
	})

	t.Run("body is closed", func(t *testing.T) {
		body := &trackingBody{Reader: strings.NewReader(`{"name": "alice"}`)}
		_, _, diags := Do[payload](ctx, summary, func() (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusOK, Body: body}, nil
		})
		if diags.HasError() {
			t.Fatalf("unexpected diagnostics: %v", diags)
		}
		if !body.closed {
			t.Error("response body was not closed")
		}
	})
}

func TestDoNoContent(t *testing.T) {
	ctx := context.Background()
	const summary = "Unable to do the thing"

	for _, code := range []int{http.StatusOK, http.StatusCreated, http.StatusNoContent} {
		t.Run(fmt.Sprintf("success with %d", code), func(t *testing.T) {
			status, diags := DoNoContent(ctx, summary, serve(t, code, `{"ignored": true}`))
			if diags.HasError() {
				t.Fatalf("unexpected diagnostics: %v", diags)
			}
			if status != code {
				t.Errorf("status: got %d", status)
			}
		})
	}

	t.Run("wrong status with a Problem body", func(t *testing.T) {
		status, diags := DoNoContent(ctx, summary,
			serve(t, http.StatusForbidden, `{"title": "Forbidden", "detail": "not allowed"}`))
		if status != http.StatusForbidden {
			t.Errorf("status: got %d", status)
		}
		d := singleError(t, diags)
		if want := "HTTP status code: 403 (Forbidden). Details: not allowed."; d.Detail() != want {
			t.Errorf("detail: got %q, want %q", d.Detail(), want)
		}
	})

	t.Run("transport error", func(t *testing.T) {
		status, diags := DoNoContent(ctx, summary, func() (*http.Response, error) {
			return nil, errors.New("connection refused")
		})
		if status != 0 {
			t.Errorf("status: got %d, want 0", status)
		}
		singleError(t, diags)
	})
}

type trackingBody struct {
	io.Reader
	closed bool
}

func (b *trackingBody) Close() error {
	b.closed = true
	return nil
}
