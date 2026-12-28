package unit_test

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/q4speed/1panel-dsh/server/backend/src/modules/identity/domain"
)

func TestIdentityInputs(t *testing.T) {
	var cases []struct {
		Field, Input, Error, Value string
		Confirm                    *string
	}
	data, err := os.ReadFile("../fixtures/identity/validation.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &cases); err != nil || len(cases) == 0 {
		t.Fatal("invalid fixtures", err)
	}
	for i, c := range cases {
		var v string
		var err error
		switch c.Field {
		case "loginName":
			v, err = domain.NewLoginName(c.Input)
		case "displayName":
			v, err = domain.DisplayName(c.Input)
		case "password":
			confirm := c.Input
			if c.Confirm != nil {
				confirm = *c.Confirm
			}
			v, err = domain.FormalPassword(c.Input, confirm)
		default:
			t.Fatalf("unrecognized validation field in case %d", i)
		}
		if (err == nil) != (c.Error == "") || (err != nil && err.Error() != c.Error) || v != c.Value {
			t.Errorf("case %d (%s) error %v, unexpected validation result", i, c.Field, err)
		}
	}
}
