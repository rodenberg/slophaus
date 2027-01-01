package secretscan

import (
	"strings"
	"testing"
)

func TestRedact(t *testing.T) {
	key := "AKIA" + "ABCDEFGHIJKLMNOP"
	other := "AKIA" + "QRSTUVWXYZ234567"
	diff := strings.Join([]string{
		"-old = " + key,
		"+new = " + key + " " + other,
		"+-----BEGIN " + "PRIVATE KEY-----",
		"+MIIEvQIBADANBgkqhkiG9w0BAQEFAASC",
		"+-----END " + "PRIVATE KEY-----",
		"+plain line",
	}, "\n")
	result := Redact(diff)
	for _, secret := range []string{key, other, "MIIEvQ"} {
		if strings.Contains(result, secret) {
			t.Errorf("%q was not redacted:\n%s", secret, result)
		}
	}
	if !strings.Contains(result, "+plain line") {
		t.Errorf("an ordinary line was lost:\n%s", result)
	}
}
