package mask

import (
	"errors"
	"strings"
	"testing"
)

func TestMaskLevelsByField(t *testing.T) {
	m := New()
	cases := []struct {
		field Field
		want  map[Level]string
	}{
		{
			field: Field{Name: "email", Kind: KindEmail, Value: "alice@example.com"},
			want: map[Level]string{
				LevelAnonymous: "*****@example.com",
				LevelSupport:   "a****@example.com",
				LevelAdmin:     "al***@example.com",
			},
		},
		{
			field: Field{Name: "phone", Kind: KindPhone, Value: "13812345678"},
			want: map[Level]string{
				LevelAnonymous: "***********",
				LevelSupport:   "*********78",
				LevelAdmin:     "*******5678",
			},
		},
		{
			field: Field{Name: "idcard", Kind: KindIDCard, Value: "310101199001011234"},
			want: map[Level]string{
				LevelAnonymous: "******************",
				LevelSupport:   "******************",
				LevelAdmin:     "**************1234",
			},
		},
		{
			field: Field{Name: "name", Kind: KindName, Value: "Alice"},
			want: map[Level]string{
				LevelAnonymous: "*****",
				LevelSupport:   "*****",
				LevelAdmin:     "*****",
			},
		},
	}

	for _, tc := range cases {
		for level, want := range tc.want {
			view, err := m.Mask(tc.field, level)
			if err != nil {
				t.Fatalf("mask %s level %d: %v", tc.field.Name, level, err)
			}
			if view.Masked != want {
				t.Errorf("mask %s level %d = %q, want %q", tc.field.Name, level, view.Masked, want)
			}
			if strings.Contains(view.Masked, tc.field.Value) {
				t.Errorf("mask %s level %d leaked full raw value", tc.field.Name, level)
			}
		}
	}
}

func TestMaskFailureNeverExposesValue(t *testing.T) {
	m := New()
	bad := Field{Name: "email", Kind: KindEmail, Value: "not-an-email"}
	view, err := m.Mask(bad, LevelAdmin)
	if err == nil {
		t.Fatal("expected masking failure")
	}
	var fail Failure
	if !errors.As(err, &fail) {
		t.Fatalf("expected Failure, got %T", err)
	}
	if strings.Contains(fail.Error(), "not-an-email") {
		t.Errorf("failure error leaked raw value: %v", err)
	}
	if view.Masked != "" {
		t.Errorf("failed masking must not emit masked content, got %q", view.Masked)
	}
}

func TestInferKind(t *testing.T) {
	cases := map[string]Kind{
		"user_email":   KindEmail,
		"mobile":       KindPhone,
		"full_name":    KindName,
		"idcard_no":    KindIDCard,
		"home_address": KindAddress,
		"freeform":     KindUnknown,
	}
	for name, want := range cases {
		if got := InferKind(name); got != want {
			t.Errorf("InferKind(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestDirectoryResolveUnknownIsAnonymous(t *testing.T) {
	dir := NewDirectory([]Caller{{ID: "admin-1", Level: LevelAdmin}})
	if got := dir.Resolve("forged-token"); got.Level != LevelAnonymous {
		t.Errorf("unknown token level = %v, want anonymous", got.Level)
	}
	if got := dir.Resolve("admin-1"); got.Level != LevelAdmin {
		t.Errorf("known token level = %v, want admin", got.Level)
	}
}
