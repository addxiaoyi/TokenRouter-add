package postgres

// landed_billing_insert_test.go covers usage insert argument alignment for
// the landed billing group column. The column appends at the end of the
// descriptor so existing positional arguments keep their meaning.

import (
	"database/sql"
	"testing"

	"github.com/TokenFlux/TokenRouter/internal/usage"
)

// TestPrepareUsageLogInsertAppendsBillingGroup prepares a landed usage row
// for insertion. It checks argument count matches the column descriptor and
// the final argument carries the billing group identity.
func TestPrepareUsageLogInsertAppendsBillingGroup(t *testing.T) {
	entryID, billingID := int64(10), int64(20)
	prepared := prepareUsageLogInsert(&usage.UsageLog{
		UserID:         7,
		APIKeyID:       1,
		ProviderID:     5,
		RequestID:      "req-1",
		Model:          "m",
		GroupID:        &entryID,
		BillingGroupID: &billingID,
	})
	if len(prepared.args) != len(usageLogInsertSchema) {
		t.Fatalf("args = %d, schema columns = %d", len(prepared.args), len(usageLogInsertSchema))
	}
	last := usageLogInsertSchema[len(usageLogInsertSchema)-1]
	if last.name != "billing_group_id" {
		t.Fatalf("last column = %q, want billing_group_id", last.name)
	}
	got, ok := prepared.args[len(prepared.args)-1].(sql.NullInt64)
	if !ok || !got.Valid || got.Int64 != billingID {
		t.Fatalf("last arg = %v, want billing group %d", prepared.args[len(prepared.args)-1], billingID)
	}
}
