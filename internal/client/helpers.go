package client

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

// HandleHttpErrorAsProblem logs HTTP response bodies that have the APIProblemSchema type.
// It won't fail on other types of errors, but will log less details. Avoid using this function on API routes
// that don't return the ApiProblemSchema type on error.
//
// The diagnostic detail reads like "HTTP status code: 400 (Bad Request). Details: name must not be blank.".
func HandleHttpErrorAsProblem(ctx context.Context, diagnostics *diag.Diagnostics, summary string, httpStatusCode int, httpResponseBody []byte) {
	var problem ApiProblemSchema
	if err := json.Unmarshal(httpResponseBody, &problem); err != nil {
		// Could not parse the provided body as a generic APIProblemSchema (maybe the API isn't returning this type
		// on error, or the body is empty). This is not a fatal error as this function could be used with APIs that
		// don't use the Problem type on error, or on empty body (e.g a 404 that will be handled by the caller anyway).
		tflog.Debug(ctx, fmt.Sprintf("Failed to unmarshal response body as a Problem: %s", err))
	}

	message := fmt.Sprintf("HTTP status code: %d", httpStatusCode)

	title := http.StatusText(httpStatusCode)
	if problem.Title != nil && *problem.Title != "" {
		title = *problem.Title
	}
	if title != "" {
		message += fmt.Sprintf(" (%s)", title)
	}

	if problem.Detail != nil && *problem.Detail != "" {
		message += fmt.Sprintf(". Details: %s.", strings.TrimSuffix(*problem.Detail, "."))
	}

	diagnostics.AddError(summary, message)
}

func getUnionType(union []byte) (string, error) {
	m := make(map[string]any)
	if err := json.Unmarshal(union, &m); err != nil {
		return "", fmt.Errorf("couldn't parse parameters as JSON: %s", err)
	}

	t, ok := m["type"]
	if !ok {
		return "", fmt.Errorf("'type' field not found in parameters")
	}

	typeStr, ok := t.(string)
	if !ok {
		return "", fmt.Errorf("expected 'type' field to be a string, got %T", t)
	}

	return typeStr, nil
}

// GetSourceType returns the API type of the source from the parameters (in uppercase).
// This capability is not natively exposed by the generated client code.
func GetSourceType(dto PublicGetSourceDto_Parameters) (string, error) {
	// This function must live in this package, in order to be able to access the private
	// dto.union field.
	return getUnionType(dto.union)
}

// GetDomainDynamicDomainConditionType returns the API type of the dynamic domain condition.
// This capability is not natively exposed by the generated client code.
func GetDomainDynamicDomainConditionType(dto PublicDynamicDomainContentDefinitionDto_Conditions_Item) (string, error) {
	// This function must live in this package, in order to be able to access the private
	// dto.union field.
	return getUnionType(dto.union)
}

// GetDomainContentDefinitionType returns the API type of the domain content definition.
// This capability is not natively exposed by the generated client code.
func GetDomainContentDefinitionType(dto PublicGetDomainDto_AssetContentDefinition) (string, error) {
	// This function must live in this package, in order to be able to access the private
	// dto.union field.
	return getUnionType(dto.union)
}
