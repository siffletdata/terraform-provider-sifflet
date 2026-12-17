package providertests

import (
	"fmt"
	"os"
	"testing"
)

// BigQueryTableURI returns the URI of a table of the BigQuery dataset set up by the modules of testing/ (see
// testing/README.md), such as "orders" or "customers". The test is skipped when SIFFLET_TEST_BIGQUERY_PROJECT_ID,
// the GCP project holding this dataset, isn't set.
func BigQueryTableURI(t *testing.T, table string) string {
	t.Helper()
	projectID := os.Getenv("SIFFLET_TEST_BIGQUERY_PROJECT_ID")
	if projectID == "" {
		t.Skip("SIFFLET_TEST_BIGQUERY_PROJECT_ID is not set, see testing/README.md")
	}
	return fmt.Sprintf("bigquery://%s.sifflet_tf_provider_tests.%s", projectID, table)
}
