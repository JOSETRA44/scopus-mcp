package domain

import (
	"fmt"
	"strings"
	"testing"
)

func TestCredentialsNeverPrint(t *testing.T) {
	c := Credentials{APIKey: "secret-key", InstToken: "secret-token"}
	for _, s := range []string{fmt.Sprint(c), fmt.Sprintf("%v %+v %#v %s", c, c, c, c)} {
		if strings.Contains(s, "secret") {
			t.Fatalf("credentials leaked: %s", s)
		}
	}
}

func TestCredentialsValidate(t *testing.T) {
	for _, c := range []Credentials{{}, {APIKey: "a\nb"}, {APIKey: "ok", InstToken: "x y"}, {APIKey: strings.Repeat("k", 300)}} {
		if c.Validate() == nil {
			t.Errorf("%q must be invalid", c.APIKey)
		}
	}
	if (Credentials{APIKey: "abc"}).Validate() != nil {
		t.Fatal("valid key rejected")
	}
}
