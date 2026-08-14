package codec

import (
	"bytes"
	"strings"
	"testing"

	"github.com/ygmrs/skillwire/internal/domain"
)

func TestMarshalIndentDeterministic(t *testing.T) {
	value := map[string]any{
		"z": 1,
		"a": map[string]any{"y": 2, "b": 3},
	}
	first, err := MarshalIndent(value)
	if err != nil {
		t.Fatal(err)
	}
	second, err := MarshalIndent(value)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, second) {
		t.Fatalf("output is not deterministic:\n%s\n%s", first, second)
	}
	if first[len(first)-1] != '\n' {
		t.Fatal("expected trailing newline")
	}
}

func TestDecodeStrictRejectsUnknownFields(t *testing.T) {
	var target struct {
		Name string `json:"name"`
	}
	err := DecodeStrict(strings.NewReader(`{"name":"skillwire","unknown":true}`), &target)
	if err == nil {
		t.Fatal("expected unknown field error")
	}
}

func TestDecodeStrictRejectsTrailingValue(t *testing.T) {
	var target map[string]any
	err := DecodeStrict(strings.NewReader(`{} {}`), &target)
	if err == nil {
		t.Fatal("expected trailing value error")
	}
}

func TestUnverifiedVerificationOmitsRepositoryFingerprint(t *testing.T) {
	value := struct {
		Verification domain.VerificationRecord `json:"verification"`
	}{
		Verification: domain.VerificationRecord{
			Status: domain.VerificationUnverified,
		},
	}

	data, err := MarshalIndent(value)
	if err != nil {
		t.Fatal(err)
	}

	if bytes.Contains(data, []byte(`"repositoryFingerprint"`)) {
		t.Fatalf(
			"unexpected repositoryFingerprint in unverified record:\n%s",
			data,
		)
	}
}
