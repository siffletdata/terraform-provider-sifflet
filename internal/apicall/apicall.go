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
// A Call is almost always a closure around one of the raw methods of the generated client
// (see sifflet.ClientWithResponses).
//
// A Call must:
//
//   - pass the caller's context to the client method, to apply timeouts
//   - return the response and the error exactly as the client method returned them, without
//     checking the status code, reading the body or closing it (do not use the WithResponses variants
//     of the generated API clients, which consume the body)
//   - return a non-nil error only when no usable response was received (the request couldn't be
//     built or sent, the connection failed, the context was cancelled...). Non-2xx status code
//     are not errors.
//
// A Call is called only once. Retries on transient failures (connection
// errors, 429 and 5xx) already happen in the HTTP client the generated client is built on (see
// the tfhttp package), so a Call must not retry by itself.
type Call func() (*http.Response, error)

// Do runs call, reads the response body, and decodes it into T when the HTTP status code is 2xx.
// A 2xx response without a JSON body (such as 204 No Content) is a decode error: use DoNoContent
// for those calls.
//
// Any other status code adds an error diagnostic built by sifflet.HandleHttpErrorAsProblem and
// returns the zero value of T.
// If call returns an error, the status code is set to 0.
//
// Callers are free to discard the diagnostics when a non-2xx status code is expected.
//
// Returns the decoded value of T, the status code, and any diagnostics.
func Do[T any](ctx context.Context, summary string, call Call) (T, int, diag.Diagnostics) {
	var result T

	status, body, diags := run(ctx, summary, call)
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
	status, _, diags := run(ctx, summary, call)
	return status, diags
}

// run performs the call and reads its body. It returns an error diagnostic when the call fails,
// the body can't be read, or the status code isn't 2xx.
func run(ctx context.Context, summary string, call Call) (int, []byte, diag.Diagnostics) {
	var diags diag.Diagnostics

	resp, err := call()
	// resp is usually nil when err isn't, but net/http may return both (e.g. on a failed redirect).
	if resp != nil && resp.Body != nil {
		// A failure to close the body has no bearing on the outcome of the call.
		defer func() { _ = resp.Body.Close() }()
	}
	if err != nil {
		diags.AddError(summary, err.Error())
		return 0, nil, diags
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBodySize+1))
	if err == nil && len(body) > maxBodySize {
		err = fmt.Errorf("response body exceeds %d bytes", maxBodySize)
	}

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		sifflet.HandleHttpErrorAsProblem(ctx, &diags, summary, resp.StatusCode, body)
		return resp.StatusCode, nil, diags
	}

	if err != nil {
		diags.AddError(summary, fmt.Sprintf("Could not read the API response (HTTP status code %d): %s", resp.StatusCode, err))
		return resp.StatusCode, nil, diags
	}

	return resp.StatusCode, body, diags
}
