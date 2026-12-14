package parameters_v2

import (
	"context"
	"encoding/json"
	"testing"

	sifflet "terraform-provider-sifflet/internal/client"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// sourceTypeCase is the parameters block of one source type, and the body that must be sent to the API to create or
// update a source named "my-source" with these parameters.
type sourceTypeCase struct {
	desc       string
	sourceType string
	params     map[string]attr.Value
	body       string
}

var (
	str               = types.StringValue
	null              = types.StringNull()
	gitConnectionType = types.ObjectType{AttrTypes: map[string]attr.Type{
		"auth_type": types.StringType, "branch": types.StringType, "secret_id": types.StringType, "url": types.StringType,
	}}
)

var sourceTypeCases = []sourceTypeCase{
	{
		sourceType: "airflow",
		params:     map[string]attr.Value{"host": str("airflow.example.com"), "port": types.Int32Value(8080), "credentials": str("creds"), "schedule": str("@daily")},
		body:       `{"name":"my-source","type":"AIRFLOW","credentials":"creds","schedule":"@daily","airflowInformation":{"host":"airflow.example.com","port":8080}}`,
	},
	{
		sourceType: "athena",
		params: map[string]attr.Value{"datasource": str("AwsDataCatalog"), "region": str("eu-west-1"), "role_arn": str("arn:aws:iam::123:role/r"),
			"s3_output_location": str("s3://bucket"), "vpc_url": str("vpc"), "workgroup": str("primary"), "schedule": str("@daily")},
		body: `{"name":"my-source","type":"ATHENA","schedule":"@daily","athenaInformation":{"datasource":"AwsDataCatalog","region":"eu-west-1","roleArn":"arn:aws:iam::123:role/r","s3OutputLocation":"s3://bucket","vpcUrl":"vpc","workgroup":"primary"}}`,
	},
	{
		desc:       "optional attributes omitted",
		sourceType: "athena",
		params: map[string]attr.Value{"datasource": str("AwsDataCatalog"), "region": str("eu-west-1"), "role_arn": str("arn:aws:iam::123:role/r"),
			"s3_output_location": null, "vpc_url": null, "workgroup": str("primary"), "schedule": null},
		body: `{"name":"my-source","type":"ATHENA","schedule":null,"athenaInformation":{"datasource":"AwsDataCatalog","region":"eu-west-1","roleArn":"arn:aws:iam::123:role/r","workgroup":"primary"}}`,
	},
	{
		sourceType: "bigquery",
		params:     map[string]attr.Value{"project_id": str("project"), "billing_project_id": str("billing"), "credentials": str("creds"), "schedule": str("@daily")},
		body:       `{"name":"my-source","type":"BIGQUERY","credentials":"creds","schedule":"@daily","bigQueryInformation":{"projectId":"project","billingProjectId":"billing"}}`,
	},
	{
		sourceType: "bigquery",
		params:     map[string]attr.Value{"project_id": str("project"), "billing_project_id": null, "credentials": str("creds"), "schedule": null},
		body:       `{"name":"my-source","type":"BIGQUERY","credentials":"creds","schedule":null,"bigQueryInformation":{"projectId":"project"}}`,
	},
	{
		sourceType: "databricks",
		params:     map[string]attr.Value{"host": str("dbc.example.com"), "http_path": str("/sql"), "port": types.Int32Value(443), "credentials": str("creds"), "schedule": str("@daily")},
		body:       `{"name":"my-source","type":"DATABRICKS","credentials":"creds","schedule":"@daily","databricksInformation":{"host":"dbc.example.com","httpPath":"/sql","port":443}}`,
	},
	{
		sourceType: "dbt",
		params:     map[string]attr.Value{"project_name": str("project"), "target": str("prod")},
		body:       `{"name":"my-source","type":"DBT","dbtInformation":{"projectName":"project","target":"prod"}}`,
	},
	{
		sourceType: "dbtcloud",
		params:     map[string]attr.Value{"account_id": str("42"), "base_url": str("https://cloud.getdbt.com"), "credentials": str("creds"), "schedule": str("@daily")},
		body:       `{"name":"my-source","type":"DBTCLOUD","credentials":"creds","schedule":"@daily","dbtCloudInformation":{"accountId":"42","baseUrl":"https://cloud.getdbt.com"}}`,
	},
	{
		sourceType: "fivetran",
		params:     map[string]attr.Value{"host": str("https://api.fivetran.com"), "credentials": str("creds"), "schedule": str("@daily")},
		body:       `{"name":"my-source","type":"FIVETRAN","credentials":"creds","schedule":"@daily","fivetranInformation":{"host":"https://api.fivetran.com"}}`,
	},
	{
		sourceType: "looker",
		params: map[string]attr.Value{"host": str("looker.example.com"), "credentials": str("creds"), "schedule": str("@daily"),
			"git_connections": types.ListValueMust(gitConnectionType, []attr.Value{
				types.ObjectValueMust(gitConnectionType.AttrTypes, map[string]attr.Value{
					"auth_type": str("SSH"), "branch": str("main"), "secret_id": str("secret"), "url": str("git@example.com:repo.git"),
				}),
			})},
		body: `{"name":"my-source","type":"LOOKER","credentials":"creds","schedule":"@daily","lookerInformation":{"host":"looker.example.com","gitConnections":[{"authType":"SSH","branch":"main","secretId":"secret","url":"git@example.com:repo.git"}]}}`,
	},
	{
		sourceType: "mssql",
		params:     map[string]attr.Value{"host": str("mssql.example.com"), "database": str("db"), "port": types.Int32Value(1433), "ssl": types.BoolValue(true), "credentials": str("creds"), "schedule": str("@daily")},
		body:       `{"name":"my-source","type":"MSSQL","credentials":"creds","schedule":"@daily","mssqlInformation":{"host":"mssql.example.com","database":"db","port":1433,"ssl":true}}`,
	},
	{
		sourceType: "mysql",
		params:     map[string]attr.Value{"host": str("mysql.example.com"), "database": str("db"), "port": types.Int32Value(3306), "mysql_tls_version": str("TLS_V_1_3"), "credentials": str("creds"), "schedule": str("@daily")},
		body:       `{"name":"my-source","type":"MYSQL","credentials":"creds","schedule":"@daily","mysqlInformation":{"host":"mysql.example.com","database":"db","port":3306,"mysqlTlsVersion":"TLS_V_1_3"}}`,
	},
	{
		sourceType: "oracle",
		params:     map[string]attr.Value{"host": str("oracle.example.com"), "database": str("db"), "port": types.Int32Value(1521), "credentials": str("creds"), "schedule": str("@daily")},
		body:       `{"name":"my-source","type":"ORACLE","credentials":"creds","schedule":"@daily","oracleInformation":{"host":"oracle.example.com","database":"db","port":1521}}`,
	},
	{
		sourceType: "postgresql",
		params:     map[string]attr.Value{"host": str("pg.example.com"), "database": str("db"), "port": types.Int32Value(5432), "credentials": str("creds"), "schedule": str("@daily")},
		body:       `{"name":"my-source","type":"POSTGRESQL","credentials":"creds","schedule":"@daily","postgresqlInformation":{"host":"pg.example.com","database":"db","port":5432}}`,
	},
	{
		sourceType: "power_bi",
		params:     map[string]attr.Value{"client_id": str("client"), "tenant_id": str("tenant"), "credentials": str("creds"), "schedule": str("@daily")},
		body:       `{"name":"my-source","type":"POWER_BI","credentials":"creds","schedule":"@daily","powerBiInformation":{"clientId":"client","tenantId":"tenant"}}`,
	},
	{
		sourceType: "quicksight",
		params:     map[string]attr.Value{"account_id": str("123"), "aws_region": str("eu-west-1"), "role_arn": str("arn:aws:iam::123:role/r"), "schedule": str("@daily")},
		body:       `{"name":"my-source","type":"QUICKSIGHT","schedule":"@daily","quicksightInformation":{"accountId":"123","awsRegion":"eu-west-1","roleArn":"arn:aws:iam::123:role/r"}}`,
	},
	{
		desc:       "password authentication",
		sourceType: "redshift",
		params: map[string]attr.Value{"default_database": str("dev"), "host": str("redshift.example.com"), "port": types.Int32Value(5439), "ssl": types.BoolValue(true),
			"credentials": str("creds"), "role_arn": null, "region": null, "workgroup_name": null, "schedule": str("@daily")},
		body: `{"name":"my-source","type":"REDSHIFT","credentials":"creds","schedule":"@daily","redshiftInformation":{"defaultDatabase":"dev","host":"redshift.example.com","port":5439,"ssl":true}}`,
	},
	{
		desc:       "IAM authentication sends null credentials",
		sourceType: "redshift",
		params: map[string]attr.Value{"default_database": str("dev"), "host": str("redshift.example.com"), "port": types.Int32Value(5439), "ssl": types.BoolValue(true),
			"credentials": null, "role_arn": str("arn:aws:iam::123:role/r"), "region": str("eu-west-1"), "workgroup_name": str("wg"), "schedule": null},
		body: `{"name":"my-source","type":"REDSHIFT","credentials":null,"schedule":null,"redshiftInformation":{"defaultDatabase":"dev","host":"redshift.example.com","port":5439,"ssl":true,"roleArn":"arn:aws:iam::123:role/r","region":"eu-west-1","workgroupName":"wg"}}`,
	},
	{
		sourceType: "snowflake",
		params:     map[string]attr.Value{"account_identifier": str("account"), "warehouse": str("wh"), "credentials": str("creds"), "schedule": str("@daily")},
		body:       `{"name":"my-source","type":"SNOWFLAKE","credentials":"creds","schedule":"@daily","snowflakeInformation":{"accountIdentifier":"account","warehouse":"wh"}}`,
	},
	{
		desc:       "no schedule sends null schedule",
		sourceType: "snowflake",
		params:     map[string]attr.Value{"account_identifier": str("account"), "warehouse": str("wh"), "credentials": str("creds"), "schedule": null},
		body:       `{"name":"my-source","type":"SNOWFLAKE","credentials":"creds","schedule":null,"snowflakeInformation":{"accountIdentifier":"account","warehouse":"wh"}}`,
	},
	{
		sourceType: "synapse",
		params:     map[string]attr.Value{"host": str("synapse.example.com"), "port": types.Int32Value(1433), "credentials": str("creds"), "schedule": str("@daily")},
		body:       `{"name":"my-source","type":"SYNAPSE","credentials":"creds","schedule":"@daily","synapseInformation":{"host":"synapse.example.com","port":1433}}`,
	},
	{
		sourceType: "tableau",
		params:     map[string]attr.Value{"host": str("tableau.example.com"), "site": str("site"), "credentials": str("creds"), "schedule": str("@daily")},
		body:       `{"name":"my-source","type":"TABLEAU","credentials":"creds","schedule":"@daily","tableauInformation":{"host":"tableau.example.com","site":"site"}}`,
	},
}

func (c sourceTypeCase) name() string {
	if c.desc == "" {
		return c.sourceType
	}
	return c.sourceType + "/" + c.desc
}

// parametersObject returns the value of the "parameters" attribute holding the case's parameters.
func (c sourceTypeCase) parametersObject(t *testing.T) types.Object {
	t.Helper()
	parametersType, ok := parametersSchema().GetType().(types.ObjectType)
	if !ok {
		t.Fatalf("parameters is not an object")
	}
	values := make(map[string]attr.Value, len(parametersType.AttrTypes))
	for name, attrType := range parametersType.AttrTypes {
		objectType, isObject := attrType.(types.ObjectType)
		switch {
		case !isObject: // source_type
			values[name] = types.StringValue(c.sourceType)
		case name == c.sourceType:
			params, diags := types.ObjectValue(objectType.AttrTypes, c.params)
			requireNoError(t, diags)
			values[name] = params
		default:
			values[name] = types.ObjectNull(objectType.AttrTypes)
		}
	}
	obj, diags := types.ObjectValue(parametersType.AttrTypes, values)
	requireNoError(t, diags)
	return obj
}

func TestEverySourceTypeIsCovered(t *testing.T) {
	covered := map[string]bool{}
	for _, c := range sourceTypeCases {
		covered[c.sourceType] = true
	}
	for _, sourceType := range AllTypes() {
		if !covered[sourceType] {
			t.Errorf("no test case for source type %s", sourceType)
		}
		delete(covered, sourceType)
	}
	for sourceType := range covered {
		t.Errorf("source type %s is not registered", sourceType)
	}
}

func TestRequestBodies(t *testing.T) {
	for _, c := range sourceTypeCases {
		t.Run(c.name(), func(t *testing.T) {
			createBody, updateBody, diags := requestBodies(context.Background(), c.parametersObject(t), "my-source")
			requireNoError(t, diags)
			requireJSONEqual(t, c.body, createBody)
			requireJSONEqual(t, c.body, updateBody)
		})
	}
}

// TestReadBack checks that reading a source returns the parameters it was created with.
func TestReadBack(t *testing.T) {
	ctx := context.Background()
	for _, c := range sourceTypeCases {
		t.Run(c.name(), func(t *testing.T) {
			var response map[string]any
			if err := json.Unmarshal([]byte(c.body), &response); err != nil {
				t.Fatal(err)
			}
			response["id"] = "2d8c8a4e-3b5c-4f3e-9b8a-1c2d3e4f5a6b"
			rawResponse, err := json.Marshal(response)
			if err != nil {
				t.Fatal(err)
			}
			var dto sifflet.SiffletPublicGetSourceV2Dto
			if err := json.Unmarshal(rawResponse, &dto); err != nil {
				t.Fatal(err)
			}

			got, diags := parametersFromDto(ctx, dto)
			requireNoError(t, diags)

			if want := c.parametersObject(t); !got.Equal(want) {
				t.Errorf("unexpected parameters\nwant: %s\ngot:  %s", want, got)
			}
		})
	}
}

func parametersSchema() interface{ GetType() attr.Type } {
	return Schema()
}

func requestBodies(ctx context.Context, params types.Object, name string) ([]byte, []byte, diag.Diagnostics) {
	createDto, diags := CreateBody(ctx, params, name)
	if diags.HasError() {
		return nil, nil, diags
	}
	updateDto, diags := UpdateBody(ctx, params, name)
	if diags.HasError() {
		return nil, nil, diags
	}
	createBody, err := createDto.MarshalJSON()
	if err != nil {
		return nil, nil, diag.Diagnostics{diag.NewErrorDiagnostic("marshal", err.Error())}
	}
	updateBody, err := updateDto.MarshalJSON()
	if err != nil {
		return nil, nil, diag.Diagnostics{diag.NewErrorDiagnostic("marshal", err.Error())}
	}
	return createBody, updateBody, nil
}

func parametersFromDto(ctx context.Context, dto sifflet.SiffletPublicGetSourceV2Dto) (types.Object, diag.Diagnostics) {
	return FromDto(ctx, dto)
}

func requireNoError(t *testing.T, diags diag.Diagnostics) {
	t.Helper()
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
}

func requireJSONEqual(t *testing.T, want string, got []byte) {
	t.Helper()
	var wantValue, gotValue any
	if err := json.Unmarshal([]byte(want), &wantValue); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(got, &gotValue); err != nil {
		t.Fatal(err)
	}
	wantJSON, _ := json.Marshal(wantValue)
	gotJSON, _ := json.Marshal(gotValue)
	if string(wantJSON) != string(gotJSON) {
		t.Errorf("unexpected request body\nwant: %s\ngot:  %s", wantJSON, gotJSON)
	}
}

// TestReadBackOfOmittedFields checks that fields the API omits are read as null.
func TestReadBackOfOmittedFields(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		response string
		want     sourceTypeCase
	}{
		{
			response: `{"id":"2d8c8a4e-3b5c-4f3e-9b8a-1c2d3e4f5a6b","name":"my-source","type":"LOOKER","credentials":"creds","lookerInformation":{"host":"looker.example.com"}}`,
			want: sourceTypeCase{
				sourceType: "looker",
				params:     map[string]attr.Value{"host": str("looker.example.com"), "credentials": str("creds"), "schedule": null, "git_connections": types.ListNull(gitConnectionType)},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.want.name(), func(t *testing.T) {
			var dto sifflet.SiffletPublicGetSourceV2Dto
			if err := json.Unmarshal([]byte(tt.response), &dto); err != nil {
				t.Fatal(err)
			}

			got, diags := parametersFromDto(ctx, dto)
			requireNoError(t, diags)

			if want := tt.want.parametersObject(t); !got.Equal(want) {
				t.Errorf("unexpected parameters\nwant: %s\ngot:  %s", want, got)
			}
		})
	}
}
