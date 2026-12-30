package generate_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/xue-ding-e/gorm-gen-typedscan/generate"
	"github.com/xue-ding-e/gorm-gen-typedscan/internal/fixture/model"
)

func TestGeneratedBindings(t *testing.T) {
	got, err := generate.Source("read", &model.Item{}, model.Record{}, model.Hooked{}, model.Complex{}, model.Summary{}, model.Record{})
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("../internal/fixture/read/bindings.gen.go")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("fixture changed, run go generate from the module root")
	}
	for _, v := range []string{"row.Info.", "row.WriteOnly", "row.Attrs"} {
		if bytes.Contains(got, []byte(v)) {
			t.Errorf("unsafe binding %s", v)
		}
	}
	for _, v := range []string{"row.Details.Label", "row.Field", "row.Status"} {
		if !bytes.Contains(got, []byte(v)) {
			t.Errorf("missing %s", v)
		}
	}
}

func TestInvalidInputs(t *testing.T) {
	for _, m := range []any{nil, 42, struct{ A int }{}, &[]model.Record{}} {
		if _, err := generate.Source("read", m); err == nil {
			t.Fatalf("accepted %T", m)
		}
	}
	if _, err := generate.Source("var", model.Record{}); err == nil {
		t.Fatal("accepted keyword")
	}
	if _, err := generate.Source("read"); err == nil {
		t.Fatal("accepted empty list")
	}
	path := filepath.Join(t.TempDir(), "owned.go")
	if err := os.WriteFile(path, []byte("package owned"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := generate.WriteFile(path, "read", model.Record{}); err == nil {
		t.Fatal("overwrote hand-written code")
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "package owned" {
		t.Fatalf("file changed: %v", err)
	}
}
