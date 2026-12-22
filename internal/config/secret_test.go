package config

import (
	"fmt"
	"strings"
	"testing"
)

func TestAConfigNeverPrintsItsKey(t *testing.T) {
	cfg := Config{APIKey: "sk-secret"}
	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q"} {
		if out := fmt.Sprintf(verb, cfg); strings.Contains(out, "sk-secret") {
			t.Errorf("%s prints the key", verb)
		}
	}
}
