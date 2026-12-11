// Package apicall runs Sifflet API calls and turns their outcome into Terraform diagnostics.
//
// Typical use in a resource:
//
//	dto, status, diags := apicall.Do[sifflet.PublicUserGetDto](ctx, "Unable to read user",
//		func() (*http.Response, error) { return r.client.PublicGetUser(ctx, id) })
//	if status == http.StatusNotFound {
//		resp.State.RemoveResource(ctx)
//		return
//	}
//	resp.Diagnostics.Append(diags...)
//	if resp.Diagnostics.HasError() {
//		return
//	}
package apicall

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	sifflet "terraform-provider-sifflet/internal/client"

	"github.com/hashicorp/terraform-plugin-framework/diag"
)

// maxBodySize caps how much of a response body is read, so that a misbehaving server can't
// exhaust the provider's memory. No Sifflet API response is expected to come close.
const maxBodySize = 10 << 20 // 10 MiB

// Call performs exactly one request to the Sifflet API and returns its raw response.
//
// A Call is almost always a closure around one of the raw methods of the generated client: the
// methods of sifflet.ClientInterface, which sifflet.ClientWithResponses embeds, such as
// c.PublicGetUser(ctx, id). Don't use the ...WithResponse variants: they read and decode the
// body themselves. A Call must:
//
//   - capture the caller's context and pass it to the client method, so that the resource
//     timeouts apply to the request;
//   - return the response and the error exactly as the client method returned them, without
//     checking the status code, reading the body or closing it: Do and DoNoContent own the
//     response from then on, and always close its body;
//   - return a non-nil error only when no usable response was received (the request couldn't be
//     built or sent, the connection failed, the context was cancelled...). An HTTP error status
//     is not a Go error: it comes back as a response.
//
// A Call takes no arguments and is called once. Retries on transient failures (connection
// errors, 429 and 5xx) already happen in the HTTP client the generated client is built on (see
// the tfhttp package), so a Call must not retry by itself.
type Call func() (*http.Response, error)

// Do runs call, reads the response body, and decodes it into T when the status code is 200 OK
// or 201 Created.
//
// Any other status code adds an error diagnostic built by sifflet.HandleHttpErrorAsProblem and
// returns the zero value of T. So does a call that returns an error, in which case the returned
// status is 0. The returned status lets callers special-case some codes (typically 404 Not Found
// in Read): check it before appending the diagnostics.
//
// The body is decoded with json.Unmarshal, which calls the UnmarshalJSON method of union types.
func Do[T any](ctx context.Context, summary string, call Call) (T, int, diag.Diagnostics) {
	var result T

	status, body, diags := run(ctx, summary, call, isDecodableSuccess)
	if diags.HasError() {
		return result, status, diags
	}

	if err := json.Unmarshal(body, &result); err != nil {
		diags.AddError(summary, fmt.Sprintf("Could not decode the API response (HTTP status code %d): %s", status, err))
		return result, status, diags
	}

	return result, status, diags
}

// DoNoContent is like Do, for calls whose response body is ignored (typically Delete). Any 2xx
// status code is a success.
func DoNoContent(ctx context.Context, summary string, call Call) (int, diag.Diagnostics) {
	status, _, diags := run(ctx, summary, call, isSuccess)
	return status, diags
}

func isDecodableSuccess(status int) bool {
	return status == http.StatusOK || status == http.StatusCreated
}

func isSuccess(status int) bool {
	return status >= 200 && status < 300
}

// run performs the call and reads its body. It returns an error diagnostic when the call fails,
// the body can't be read, or ok rejects the status code.
func run(ctx context.Context, summary string, call Call, ok func(int) bool) (int, []byte, diag.Diagnostics) {
	var diags diag.Diagnostics

	resp, err := call()
	if err != nil {
		// net/http may return a response along with an error (e.g. on a failed redirect): close it.
		if resp != nil && resp.Body != nil {
			_ = resp.Body.Close()
		}
		diags.AddError(summary, err.Error())
		return 0, nil, diags
	}
	// A failure to close the body has no bearing on the outcome of the call.
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBodySize+1))
	if err == nil && len(body) > maxBodySize {
		err = fmt.Errorf("response body exceeds %d bytes", maxBodySize)
	}

	if !ok(resp.StatusCode) {
		// Even if reading the body failed, the status code is the most useful information:
		// report it, with whatever part of the body could be read.
		sifflet.HandleHttpErrorAsProblem(ctx, &diags, summary, resp.StatusCode, body)
		return resp.StatusCode, nil, diags
	}

	if err != nil {
		diags.AddError(summary, fmt.Sprintf("Could not read the API response (HTTP status code %d): %s", resp.StatusCode, err))
		return resp.StatusCode, nil, diags
	}

	return resp.StatusCode, body, diags
}
