package unit_test

import (
	"testing"

	"github.com/q4speed/1panel-dsh/server/scripts/dbdev"
)

func TestDraftSafety(t *testing.T) {
	if _, err := dbdev.Statements(); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"", "COMMIT;", "DROP TABLE accounts", "CREATE TABLE public.accounts(id int)", "SET search_path TO public", "CREATE INDEX a ON public.accounts(id)", "CREATE TABLE goose_db_version(id int)", "CREATE TABLE a(id int); END;"} {
		if _, err := dbdev.Parse(bad); err == nil {
			t.Fatalf("unexpectedly allowed %s", bad)
		}
	}
}
