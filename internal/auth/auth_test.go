package auth

import (
	"testing"
	"time"
)

func TestPassword(t *testing.T) {
	hash, err := HashPassword("correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	if !CheckPassword(hash, "correct horse battery") {
		t.Error("the right password was refused")
	}
	for _, wrong := range []string{"", "correct horse batterY"} {
		if CheckPassword(hash, wrong) {
			t.Errorf("%q was accepted", wrong)
		}
	}
	if CheckPassword("", "") || CheckPassword("nonsense", "nonsense") {
		t.Error("a malformed hash matched")
	}
}

func TestPasswordRules(t *testing.T) {
	if CheckPasswordRules("short", "ada") == nil {
		t.Error("a short password was accepted")
	}
	if CheckPasswordRules("adalovelace-1", "AdaLovelace-1") == nil {
		t.Error("the username was accepted as the password")
	}
	if err := CheckPasswordRules("a long enough one", "ada"); err != nil {
		t.Error(err)
	}
}

func TestSetupCode(t *testing.T) {
	code := NewSetupCode()
	if len(code) != 14 || NormalizeSetupCode(code) != code {
		t.Errorf("odd setup code %q", code)
	}
	if got := NormalizeSetupCode(" k7qpm2xd 9rta "); got != "K7QP-M2XD-9RTA" {
		t.Errorf("NormalizeSetupCode = %q", got)
	}
}

func TestLimiter(t *testing.T) {
	l := NewLimiter(2, time.Minute, 3*time.Minute)
	now := time.Now()
	l.now = func() time.Time { return now }
	l.Fail("ada")
	l.Fail("ada")
	if l.Wait("ada") != 0 {
		t.Error("locked before the free attempts ran out")
	}
	l.Fail("ada")
	if got := l.Wait("ada"); got != time.Minute {
		t.Errorf("first lock = %v, want 1m", got)
	}
	l.Fail("ada")
	l.Fail("ada")
	if got := l.Wait("ada"); got != 3*time.Minute {
		t.Errorf("lock = %v, want the 3m maximum", got)
	}
	if l.Wait("grace") != 0 {
		t.Error("someone else was locked")
	}
	l.Succeed("ada")
	if l.Wait("ada") != 0 {
		t.Error("still locked after a success")
	}
}
