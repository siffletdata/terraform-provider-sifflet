package source_v2

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	sifflet "terraform-provider-sifflet/internal/client"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// sourceTypeExample is an example of parameters for one source type, with every attribute set.
type sourceTypeExample struct {
	// attributes are the attributes of the nested attribute of the source type.
	attributes map[string]attr.Value

	// createDto and updateDto return the generated types of the request bodies for this source type.
	// The request body built from attributes must be what these types produce: this is what checks that
	// the attribute names match the API, and that null attributes are omitted or sent as null as the API
	// expects.
	createDto func() any
	updateDto func() any
}

var (
	exampleCredentials = types.StringValue("my-credentials")
	exampleSchedule    = types.StringValue("@daily")
)

var sourceTypeExamples = map[string]sourceTypeExample{
	"airflow": {
		attributes: map[string]attr.Value{
			"host":        types.StringValue("airflow.example.com"),
			"port":        types.Int32Value(8080),
			"credentials": exampleCredentials,
			"schedule":    exampleSchedule,
		},
		createDto: func() any { return &sifflet.PublicCreateAirflowSourceV2Dto{} },
		updateDto: func() any { return &sifflet.PublicUpdateAirflowSourceV2Dto{} },
	},
	"athena": {
		attributes: map[string]attr.Value{
			"datasource":         types.StringValue("AwsDataCatalog"),
			"region":             types.StringValue("eu-west-1"),
			"role_arn":           types.StringValue("arn:aws:iam::123456789012:role/role"),
			"s3_output_location": types.StringValue("s3://bucket/path"),
			"vpc_url":            types.StringValue("https://vpce.example.com"),
			"workgroup":          types.StringValue("primary"),
			"schedule":           exampleSchedule,
		},
		createDto: func() any { return &sifflet.PublicCreateAthenaSourceV2Dto{} },
		updateDto: func() any { return &sifflet.PublicUpdateAthenaSourceV2Dto{} },
	},
	"bigquery": {
		attributes: map[string]attr.Value{
			"project_id":         types.StringValue("my-project"),
			"billing_project_id": types.StringValue("my-billing-project"),
			"credentials":        exampleCredentials,
			"schedule":           exampleSchedule,
		},
		createDto: func() any { return &sifflet.PublicCreateBigQuerySourceV2Dto{} },
		updateDto: func() any { return &sifflet.PublicUpdateBigQuerySourceV2Dto{} },
	},
	"databricks": {
		attributes: map[string]attr.Value{
			"host":        types.StringValue("databricks.example.com"),
			"http_path":   types.StringValue("/sql/1.0/warehouses/abc"),
			"port":        types.Int32Value(443),
			"credentials": exampleCredentials,
			"schedule":    exampleSchedule,
		},
		createDto: func() any { return &sifflet.PublicCreateDatabricksSourceV2Dto{} },
		updateDto: func() any { return &sifflet.PublicUpdateDatabricksSourceV2Dto{} },
	},
	"dbt": {
		attributes: map[string]attr.Value{
			"project_name": types.StringValue("my_project"),
			"target":       types.StringValue("prod"),
		},
		createDto: func() any { return &sifflet.PublicCreateDbtSourceV2Dto{} },
		updateDto: func() any { return &sifflet.PublicUpdateDbtSourceV2Dto{} },
	},
	"dbtcloud": {
		attributes: map[string]attr.Value{
			"account_id":  types.StringValue("1234"),
			"base_url":    types.StringValue("https://cloud.getdbt.com"),
			"credentials": exampleCredentials,
			"schedule":    exampleSchedule,
		},
		createDto: func() any { return &sifflet.PublicCreateDbtCloudSourceV2Dto{} },
		updateDto: func() any { return &sifflet.PublicUpdateDbtCloudSourceV2Dto{} },
	},
	"fivetran": {
		attributes: map[string]attr.Value{
			"host":        types.StringValue("https://api.fivetran.com"),
			"credentials": exampleCredentials,
			"schedule":    exampleSchedule,
		},
		createDto: func() any { return &sifflet.PublicCreateFivetranSourceV2Dto{} },
		updateDto: func() any { return &sifflet.PublicUpdateFivetranSourceV2Dto{} },
	},
	"looker": {
		attributes: map[string]attr.Value{
			"git_connections": types.ListValueMust(lookerGitConnectionType(), []attr.Value{
				types.ObjectValueMust(lookerGitConnectionType().AttrTypes, map[string]attr.Value{
					"auth_type": types.StringValue("SSH"),
					"branch":    types.StringValue("main"),
					"secret_id": types.StringValue("my-secret"),
					"url":       types.StringValue("git@example.com:org/repo.git"),
				}),
			}),
			"host":        types.StringValue("https://example.looker.com/api/4.0"),
			"credentials": exampleCredentials,
			"schedule":    exampleSchedule,
		},
		createDto: func() any { return &sifflet.PublicCreateLookerSourceV2Dto{} },
		updateDto: func() any { return &sifflet.PublicUpdateLookerSourceV2Dto{} },
	},
	"mssql": {
		attributes: map[string]attr.Value{
			"host":        types.StringValue("mssql.example.com"),
			"database":    types.StringValue("db"),
			"port":        types.Int32Value(1433),
			"ssl":         types.BoolValue(false),
			"credentials": exampleCredentials,
			"schedule":    exampleSchedule,
		},
		createDto: func() any { return &sifflet.PublicCreateMssqlSourceV2Dto{} },
		updateDto: func() any { return &sifflet.PublicUpdateMssqlSourceV2Dto{} },
	},
	"mysql": {
		attributes: map[string]attr.Value{
			"host":              types.StringValue("mysql.example.com"),
			"database":          types.StringValue("db"),
			"port":              types.Int32Value(3306),
			"mysql_tls_version": types.StringValue("TLS_V_1_3"),
			"credentials":       exampleCredentials,
			"schedule":          exampleSchedule,
		},
		createDto: func() any { return &sifflet.PublicCreateMysqlSourceV2Dto{} },
		updateDto: func() any { return &sifflet.PublicUpdateMysqlSourceV2Dto{} },
	},
	"oracle": {
		attributes: map[string]attr.Value{
			"host":        types.StringValue("oracle.example.com"),
			"database":    types.StringValue("db"),
			"port":        types.Int32Value(1521),
			"credentials": exampleCredentials,
			"schedule":    exampleSchedule,
		},
		createDto: func() any { return &sifflet.PublicCreateOracleSourceV2Dto{} },
		updateDto: func() any { return &sifflet.PublicUpdateOracleSourceV2Dto{} },
	},
	"postgresql": {
		attributes: map[string]attr.Value{
			"host":        types.StringValue("postgresql.example.com"),
			"database":    types.StringValue("db"),
			"port":        types.Int32Value(5432),
			"credentials": exampleCredentials,
			"schedule":    exampleSchedule,
		},
		createDto: func() any { return &sifflet.PublicCreatePostgresqlSourceV2Dto{} },
		updateDto: func() any { return &sifflet.PublicUpdatePostgresqlSourceV2Dto{} },
	},
	"power_bi": {
		attributes: map[string]attr.Value{
			"client_id":   types.StringValue("client"),
			"tenant_id":   types.StringValue("tenant"),
			"credentials": exampleCredentials,
			"schedule":    exampleSchedule,
		},
		createDto: func() any { return &sifflet.PublicCreatePowerBiSourceV2Dto{} },
		updateDto: func() any { return &sifflet.PublicUpdatePowerBiSourceV2Dto{} },
	},
	"quicksight": {
		attributes: map[string]attr.Value{
			"account_id": types.StringValue("123456789012"),
			"aws_region": types.StringValue("eu-west-1"),
			"role_arn":   types.StringValue("arn:aws:iam::123456789012:role/role"),
			"schedule":   exampleSchedule,
		},
		createDto: func() any { return &sifflet.PublicCreateQuicksightSourceV2Dto{} },
		updateDto: func() any { return &sifflet.PublicUpdateQuicksightSourceV2Dto{} },
	},
	"redshift": {
		attributes: map[string]attr.Value{
			"default_database": types.StringValue("dev"),
			"host":             types.StringValue("redshift.example.com"),
			"port":             types.Int32Value(5439),
			"ssl":              types.BoolValue(true),
			"credentials":      exampleCredentials,
			"role_arn":         types.StringValue("arn:aws:iam::123456789012:role/role"),
			"region":           types.StringValue("eu-west-1"),
			"workgroup_name":   types.StringValue("wg"),
			"schedule":         exampleSchedule,
		},
		createDto: func() any { return &sifflet.PublicCreateRedshiftSourceV2Dto{} },
		updateDto: func() any { return &sifflet.PublicUpdateRedshiftSourceV2Dto{} },
	},
	"snowflake": {
		attributes: map[string]attr.Value{
			"account_identifier": types.StringValue("org-account"),
			"warehouse":          types.StringValue("WH"),
			"credentials":        exampleCredentials,
			"schedule":           exampleSchedule,
		},
		createDto: func() any { return &sifflet.PublicCreateSnowflakeSourceV2Dto{} },
		updateDto: func() any { return &sifflet.PublicUpdateSnowflakeSourceV2Dto{} },
	},
	"synapse": {
		attributes: map[string]attr.Value{
			"host":        types.StringValue("synapse.example.com"),
			"port":        types.Int32Value(1433),
			"credentials": exampleCredentials,
			"schedule":    exampleSchedule,
		},
		createDto: func() any { return &sifflet.PublicCreateSynapseSourceV2Dto{} },
		updateDto: func() any { return &sifflet.PublicUpdateSynapseSourceV2Dto{} },
	},
	"tableau": {
		attributes: map[string]attr.Value{
			"host":        types.StringValue("https://tableau.example.com"),
			"site":        types.StringValue("my-site"),
			"credentials": exampleCredentials,
			"schedule":    exampleSchedule,
		},
		createDto: func() any { return &sifflet.PublicCreateTableauSourceV2Dto{} },
		updateDto: func() any { return &sifflet.PublicUpdateTableauSourceV2Dto{} },
	},
}

// must asserts the type of a value that the test knows.
func must[T any](value any) T {
	typed, ok := value.(T)
	if !ok {
		panic(fmt.Sprintf("expected %T, got %T", typed, value))
	}
	return typed
}

func parametersAttributeTypes() map[string]attr.Type {
	return must[types.ObjectType](parameters.SchemaAttribute().GetType()).AttrTypes
}

func lookerGitConnectionType() types.ObjectType {
	looker := must[types.ObjectType](parametersAttributeTypes()["looker"])
	gitConnections := must[types.ListType](looker.AttrTypes["git_connections"])
	return must[types.ObjectType](gitConnections.ElemType)
}

func nullOf(t *testing.T, typ attr.Type) attr.Value {
	t.Helper()
	value, err := typ.ValueFromTerraform(context.Background(), tftypes.NewValue(typ.TerraformType(context.Background()), nil))
	if err != nil {
		t.Fatal(err)
	}
	return value
}

// parametersValue builds the value of the parameters attribute for one source type. The attributes that
// aren't given are null. sourceTypeAttribute is the value of the computed source_type attribute.
func parametersValue(t *testing.T, sourceType string, attributes map[string]attr.Value, sourceTypeAttribute types.String) types.Object {
	t.Helper()
	attributeTypes := parametersAttributeTypes()

	variantTypes := must[types.ObjectType](attributeTypes[sourceType]).AttrTypes
	variant := make(map[string]attr.Value, len(variantTypes))
	for name, typ := range variantTypes {
		variant[name] = nullOf(t, typ)
	}
	maps.Copy(variant, attributes)

	all := make(map[string]attr.Value, len(attributeTypes))
	for name, typ := range attributeTypes {
		all[name] = nullOf(t, typ)
	}
	all[sourceType] = types.ObjectValueMust(variantTypes, variant)
	all["source_type"] = sourceTypeAttribute
	return types.ObjectValueMust(attributeTypes, all)
}

func requestBodyOf(t *testing.T, parameters types.Object) []byte {
	t.Helper()
	m := sourceV2Model{Name: types.StringValue("my source"), Parameters: parameters}
	body, diags := m.requestBody(context.Background())
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	return body
}

// assertMatchesGeneratedType checks that a request body is what the generated type of this request produces.
//
// The body is decoded into the generated type, rejecting the fields that the type doesn't have: this catches
// misnamed fields. The generated type is then encoded again, and must give the same JSON: this catches
// fields that are omitted while the generated type sends them as null, and the other way around. This matters
// because the API keeps the current value of the fields omitted from an update.
func assertMatchesGeneratedType(t *testing.T, body []byte, dto any) {
	t.Helper()
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dto); err != nil {
		t.Errorf("the request body doesn't match %T: %s\nbody: %s", dto, err, body)
		return
	}
	fromGeneratedType, err := json.Marshal(dto)
	if err != nil {
		t.Fatal(err)
	}

	var got, want any
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(fromGeneratedType, &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the request body differs from what %T produces\n got: %s\nwant: %s", dto, body, fromGeneratedType)
	}
}

// withoutOptionalAttributes returns the attributes of an example, with the attributes that the user can
// leave out set to null.
func withoutOptionalAttributes(t *testing.T, sourceType string, attributes map[string]attr.Value) map[string]attr.Value {
	t.Helper()
	variant := must[schema.SingleNestedAttribute](must[schema.SingleNestedAttribute](parameters.SchemaAttribute()).Attributes[sourceType])
	out := maps.Clone(attributes)
	for name, attribute := range variant.Attributes {
		// Optional and computed attributes have a default value: they're never null in a plan.
		if attribute.IsOptional() && !attribute.IsComputed() {
			out[name] = nullOf(t, attribute.GetType())
		}
	}
	return out
}

func TestEverySourceTypeHasAnExample(t *testing.T) {
	got := slices.Sorted(maps.Keys(sourceTypeExamples))
	want := slices.Sorted(maps.Keys(sourceTypes))
	if !slices.Equal(got, want) {
		t.Errorf("sourceTypeExamples must have one example per source type.\n got: %v\nwant: %v", got, want)
	}
	for name, example := range sourceTypeExamples {
		variantTypes := must[types.ObjectType](parametersAttributeTypes()[name]).AttrTypes
		if len(example.attributes) != len(variantTypes) {
			t.Errorf("%s: the example must set every attribute (%d of %d set)", name, len(example.attributes), len(variantTypes))
		}
	}
}

// TestSourceTypeRequestsMatchTheApi checks, for each source type, that the request body is what the generated
// types of the API produce (see assertMatchesGeneratedType), with and without the optional attributes, and
// that reading it back gives the same value.
func TestSourceTypeRequestsMatchTheApi(t *testing.T) {
	for name, example := range sourceTypeExamples {
		t.Run(name, func(t *testing.T) {
			planned := parametersValue(t, name, example.attributes, types.StringUnknown())
			body := requestBodyOf(t, planned)

			assertMatchesGeneratedType(t, body, example.createDto())
			assertMatchesGeneratedType(t, body, example.updateDto())

			minimal := withoutOptionalAttributes(t, name, example.attributes)
			minimalBody := requestBodyOf(t, parametersValue(t, name, minimal, types.StringUnknown()))
			assertMatchesGeneratedType(t, minimalBody, example.createDto())
			assertMatchesGeneratedType(t, minimalBody, example.updateDto())

			var fields map[string]any
			if err := json.Unmarshal(body, &fields); err != nil {
				t.Fatal(err)
			}
			if fields["name"] != "my source" || fields["type"] != sourceTypes[name].apiType {
				t.Errorf("unexpected name or type in %s", body)
			}
			if _, ok := fields[sourceTypes[name].informationKey].(map[string]any); !ok {
				t.Errorf("missing %s in %s", sourceTypes[name].informationKey, body)
			}

			// The API returns what it was sent, plus the ID of the source.
			fields["id"] = "0199a8a5-0000-7000-8000-000000000000"
			response, _ := json.Marshal(fields)
			got, diags := sourceV2ModelFromResponse(context.Background(), response, sourceV2Model{Parameters: planned})
			if diags.HasError() {
				t.Fatalf("unexpected diagnostics: %v", diags)
			}
			want := parametersValue(t, name, example.attributes, types.StringValue(name))
			if !got.Parameters.Equal(want) {
				t.Errorf("unexpected parameters\n got: %s\nwant: %s", got.Parameters, want)
			}
			if got.ID.ValueString() != fields["id"] || got.Name.ValueString() != "my source" {
				t.Errorf("unexpected ID or name: %s, %s", got.ID, got.Name)
			}
		})
	}
}

// The API keeps the existing schedule of a source when it's omitted from an update: an explicit null is
// needed to remove it.
func TestRemovedScheduleIsSentAsNull(t *testing.T) {
	for name, sourceType := range sourceTypes {
		if _, hasSchedule := sourceType.topLevel["schedule"]; !hasSchedule {
			continue
		}
		attributes := maps.Clone(sourceTypeExamples[name].attributes)
		attributes["schedule"] = types.StringNull()
		body := requestBodyOf(t, parametersValue(t, name, attributes, types.StringUnknown()))

		var fields map[string]any
		if err := json.Unmarshal(body, &fields); err != nil {
			t.Fatal(err)
		}
		if schedule, present := fields["schedule"]; !present || schedule != nil {
			t.Errorf("%s: expected an explicit null schedule, got %s", name, body)
		}
	}
}

// The API keeps the existing credentials of a Redshift source when they are omitted from an update: an
// explicit null is needed to switch to IAM authentication.
func TestRedshiftSendsNullCredentialsWithIam(t *testing.T) {
	attributes := maps.Clone(sourceTypeExamples["redshift"].attributes)
	attributes["credentials"] = types.StringNull()
	attributes["region"] = types.StringNull()
	body := requestBodyOf(t, parametersValue(t, "redshift", attributes, types.StringUnknown()))

	var fields map[string]any
	if err := json.Unmarshal(body, &fields); err != nil {
		t.Fatal(err)
	}
	if credentials, present := fields["credentials"]; !present || credentials != nil {
		t.Errorf("expected explicit null credentials, got %s", body)
	}
	information := must[map[string]any](fields["redshiftInformation"])
	if _, present := information["region"]; present {
		t.Errorf("expected region to be omitted, got %s", body)
	}
	if information["roleArn"] != "arn:aws:iam::123456789012:role/role" {
		t.Errorf("unexpected redshiftInformation in %s", body)
	}
}

// Optional attributes of the "information" object are omitted when they're null. The schedule is the
// exception: see TestRemovedScheduleIsSentAsNull.
func TestOptionalAttributesAreOmittedFromRequests(t *testing.T) {
	body := requestBodyOf(t, parametersValue(t, "bigquery", map[string]attr.Value{
		"project_id":  types.StringValue("my-project"),
		"credentials": exampleCredentials,
	}, types.StringUnknown()))

	want := `{"bigQueryInformation":{"projectId":"my-project"},"credentials":"my-credentials","name":"my source","schedule":null,"type":"BIGQUERY"}`
	if string(body) != want {
		t.Errorf("unexpected body\n got: %s\nwant: %s", body, want)
	}
}

func TestReadSourceWithoutOptionalFields(t *testing.T) {
	tests := map[string]struct {
		response string
		want     map[string]attr.Value
	}{
		"bigquery": {
			response: `{"id": "id", "name": "n", "type": "BIGQUERY", "credentials": "my-credentials", "bigQueryInformation": {"projectId": "my-project"}}`,
			want: map[string]attr.Value{
				"project_id":  types.StringValue("my-project"),
				"credentials": exampleCredentials,
			},
		},
		"looker": {
			response: `{"id": "id", "name": "n", "type": "LOOKER", "credentials": "my-credentials", "lookerInformation": {"host": "h"}, "newApiField": 1}`,
			want: map[string]attr.Value{
				"host":        types.StringValue("h"),
				"credentials": exampleCredentials,
			},
		},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			got, diags := sourceV2ModelFromResponse(context.Background(), []byte(test.response), sourceV2Model{})
			if diags.HasError() {
				t.Fatalf("unexpected diagnostics: %v", diags)
			}
			if want := parametersValue(t, name, test.want, types.StringValue(name)); !got.Parameters.Equal(want) {
				t.Errorf("unexpected parameters\n got: %s\nwant: %s", got.Parameters, want)
			}
		})
	}
}

func TestReadUnsupportedSourceType(t *testing.T) {
	_, diags := sourceV2ModelFromResponse(context.Background(), []byte(`{"id": "id", "name": "n", "type": "QLIK"}`), sourceV2Model{})
	if !diags.HasError() || !strings.Contains(diags[0].Detail(), `"type" = QLIK, which this version of the provider doesn't support`) {
		t.Errorf("expected an error about the unsupported source type, got %v", diags)
	}
}
