package parameters_v2

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestRedshiftToUpdateDtoSendsNullCredentialsWithIam(t *testing.T) {
	m := RedshiftParametersModel{
		DefaultDatabase: types.StringValue("dev"),
		Host:            types.StringValue("host"),
		Port:            types.Int32Value(5439),
		Ssl:             types.BoolValue(true),
		Credentials:     types.StringNull(),
		RoleArn:         types.StringValue("arn:aws:iam::123456789012:role/role"),
		Region:          types.StringNull(),
		WorkgroupName:   types.StringValue("wg"),
		Schedule:        types.StringNull(),
	}

	body, diags := m.ToUpdateDto(context.Background(), "name")
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	raw, err := body.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}

	creds, present := got["credentials"]
	if !present || creds != nil {
		t.Errorf("expected explicit null credentials, got %s", raw)
	}
	info, ok := got["redshiftInformation"].(map[string]any)
	if !ok {
		t.Fatalf("missing redshiftInformation: %s", raw)
	}
	if info["roleArn"] != "arn:aws:iam::123456789012:role/role" || info["workgroupName"] != "wg" {
		t.Errorf("unexpected redshiftInformation: %s", raw)
	}
	if _, present := info["region"]; present {
		t.Errorf("expected region to be omitted, got %s", raw)
	}
}

func TestRedshiftToUpdateDtoSendsCredentials(t *testing.T) {
	m := RedshiftParametersModel{
		DefaultDatabase: types.StringValue("dev"),
		Host:            types.StringValue("host"),
		Port:            types.Int32Value(5439),
		Ssl:             types.BoolValue(true),
		Credentials:     types.StringValue("my-creds"),
		RoleArn:         types.StringNull(),
		Region:          types.StringNull(),
		WorkgroupName:   types.StringNull(),
		Schedule:        types.StringNull(),
	}

	body, diags := m.ToUpdateDto(context.Background(), "name")
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	raw, err := body.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got["credentials"] != "my-creds" {
		t.Errorf("expected credentials to be sent, got %s", raw)
	}
	info, ok := got["redshiftInformation"].(map[string]any)
	if !ok {
		t.Fatalf("missing redshiftInformation: %s", raw)
	}
	if _, present := info["roleArn"]; present {
		t.Errorf("expected roleArn to be omitted, got %s", raw)
	}
}
