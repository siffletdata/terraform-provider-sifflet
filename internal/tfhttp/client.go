// Package tfhttp provides a [http.Client] suitable for use in this Terraform provider.
package tfhttp

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strings"

	"github.com/hashicorp/go-retryablehttp"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

const applicationName = "terraform-provider-sifflet"

// newTerraformHttpClient creates a new http.Client with additional configuration for use in the Terraform provider.
// It can log HTTP requests and responses.
func NewTerraformHttpClient(ctx context.Context, tfVersion string, providerVersion string) *http.Client {
	return newTerraformHttpClient(ctx, tfVersion, providerVersion, retryablehttp.NewClient())
}

// newTerraformHttpClient is NewTerraformHttpClient with a given retryable client, whose retry
// settings (number of retries, wait times) are kept. Tests use it to shorten the waits between retries.
func newTerraformHttpClient(ctx context.Context, tfVersion string, providerVersion string, c *retryablehttp.Client) *http.Client {
	rt := retryablehttp.RoundTripper{Client: c}
	c.Logger = httpLogger{ctx: ctx}
	c.RequestLogHook = requestLogHook
	c.ResponseLogHook = responseLogHook
	c.ErrorHandler = errorHandler

	transport := contentTypeValidatorRoundTripper{
		next: headersRoundTripper{
			headers: map[string]string{
				"User-Agent":         userAgent(tfVersion, providerVersion),
				"X-Application-Name": applicationName,
			},
			next: &rt,
		},
		contentTypeIncludes: "json",
	}
	return &http.Client{
		Transport: transport,
		// timeouts are provided by contexts, no global timeout here (since it's not possible to override it when a longer timeout would be needed)
	}
}

// errorHandler is called by retryablehttp once it gives up retrying a request.
//
// When the last attempt received a response (a status code that is retried, such as 5xx or 429), the
// response is returned to the caller like any other response, with its body unread, so that the
// caller reports the status code and the error returned by the API. The default handler of
// retryablehttp would discard it and only return "giving up after N attempt(s)".
//
// Otherwise (e.g. a network error), it returns an error that wraps the error of the last attempt.
func errorHandler(resp *http.Response, err error, numTries int) (*http.Response, error) {
	if err == nil && resp != nil {
		tflog.Warn(resp.Request.Context(), "Giving up retrying the HTTP request, returning the last response", map[string]any{
			"http.request.method":       resp.Request.Method,
			"url.full":                  resp.Request.URL.Redacted(),
			"http.response.status_code": resp.StatusCode,
			"attempts":                  numTries,
		})
		return resp, nil
	}

	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
	if err == nil {
		return nil, fmt.Errorf("giving up after %d attempt(s)", numTries)
	}
	return nil, fmt.Errorf("giving up after %d attempt(s): %w", numTries, err)
}

func userAgent(tfVersion string, providerVersion string) string {
	headerValue := fmt.Sprintf("Terraform/%s (+https://www.terraform.io) %s/%s", tfVersion, applicationName, providerVersion)
	if u := os.Getenv("TF_APPEND_USER_AGENT"); u != "" {
		headerValue = fmt.Sprintf("%s %s", headerValue, u)
	}
	return headerValue
}

// contentTypeValidatorRoundTripper is an http.RoundTripper that ensures that the Content-Type header of the response contains a given string.
// The generated client code doesn't fail if the server returns a different content type, but doesn't parse the response body if the content type is unexpected. To avoid nil pointer exception when reading responses, we validate the content type here.
type contentTypeValidatorRoundTripper struct {
	next                http.RoundTripper
	contentTypeIncludes string
}

func (t contentTypeValidatorRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := t.next.RoundTrip(req)
	if err != nil {
		return resp, err
	}

	if resp.ContentLength > 0 {

		if resp.Header.Get("Content-Type") == "" {
			return resp, fmt.Errorf("missing content-type header in server response")
		}

		if !strings.Contains(resp.Header.Get("Content-Type"), t.contentTypeIncludes) {
			return resp, fmt.Errorf(
				"unexpected content-type header in server response: expected a header containing %s, got %s",
				t.contentTypeIncludes,
				resp.Header.Get("Content-Type"))
		}

	}

	return resp, err
}

// headersRoundTripper is an http.RoundTripper that adds headers to the request before sending it.
type headersRoundTripper struct {
	next    http.RoundTripper
	headers map[string]string
}

func (t headersRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	for k, v := range t.headers {
		req.Header.Add(k, v)
	}
	return t.next.RoundTrip(req)
}
