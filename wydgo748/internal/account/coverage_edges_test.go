package account

import (
	"crypto/pbkdf2"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestPasswordVerificationAcceptsBoundaryIterationsAndExtendedSalts(t *testing.T) {
	h1, err := HashPassword("Pass123!")
	if err != nil {
		t.Fatal(err)
	}
	h2, err := HashPassword("Pass123!")
	if err != nil {
		t.Fatal(err)
	}
	if h1 == h2 || !strings.HasPrefix(h1, "pbkdf2-sha256$600000$") {
		t.Fatalf("HashPassword did not generate unique salted pbkdf2-sha256 encodings: %q vs %q", h1, h2)
	}

	extendedSalt := bytesRepeat(0x5A, 24)
	for _, iterations := range []int{100_000, 2_000_000} {
		key, err := pbkdf2.Key(sha256.New, "Boundary9!", extendedSalt, iterations, passwordKeyBytes)
		if err != nil {
			t.Fatal(err)
		}
		encoded := fmt.Sprintf("%s$%d$%s$%s",
			passwordAlgorithm,
			iterations,
			base64.RawStdEncoding.EncodeToString(extendedSalt),
			base64.RawStdEncoding.EncodeToString(key),
		)
		ok, err := VerifyPassword(encoded, "Boundary9!")
		if err != nil || !ok {
			t.Fatalf("VerifyPassword(%d rounds) = (%v, %v), want (true, nil)", iterations, ok, err)
		}
	}

	oversizedKey := base64.RawStdEncoding.EncodeToString(bytesRepeat(0x11, passwordKeyBytes+1))
	badKeyEncoded := fmt.Sprintf("%s$100000$%s$%s",
		passwordAlgorithm,
		base64.RawStdEncoding.EncodeToString(extendedSalt),
		oversizedKey,
	)
	if _, err := VerifyPassword(badKeyEncoded, "Boundary9!"); err == nil || !strings.Contains(err.Error(), "invalid hash") {
		t.Fatalf("VerifyPassword oversized key err = %v, want invalid hash", err)
	}
}

func TestCreateReportsSpecificValidationFieldsBeforeTouchingStore(t *testing.T) {
	for _, tc := range []struct {
		name, user, pass, confirm, wantField string
	}{
		{name: "short username", user: "abc", pass: "Pass123!", confirm: "Pass123!", wantField: "username"},
		{name: "overlong username", user: "abcdefghijklm", pass: "Pass123!", confirm: "Pass123!", wantField: "username"},
		{name: "space in password", user: "ValidUser", pass: "Pass 123", confirm: "Pass 123", wantField: "password"},
		{name: "mismatched confirmation", user: "ValidUser", pass: "Pass123!", confirm: "Pass123?", wantField: "passwordConfirmation"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := &registrationFailureStore{}
			_, err := Create(st, tc.user, tc.pass, tc.confirm)
			var valErr *ValidationError
			if !errors.As(err, &valErr) || valErr.Field != tc.wantField {
				t.Fatalf("Create error = %v, want ValidationError on field %q", err, tc.wantField)
			}
			if st.existsCalls != 0 || st.createCalls != 0 {
				t.Fatalf("validation failure touched store: exists=%d create=%d", st.existsCalls, st.createCalls)
			}
		})
	}
}

func bytesRepeat(b byte, n int) []byte {
	out := make([]byte, n)
	for i := range out {
		out[i] = b
	}
	return out
}
