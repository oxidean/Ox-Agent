package project

import (
	"os"
	"path/filepath"
	"testing"
)

// TestRunRetentionWindow verifies budgets.run_retention_days normalization:
// absent defaults to 30 days, 0 disables the sweep, and explicit values
// pass through.
func TestRunRetentionWindow(t *testing.T) {
	days := func(v int) *int { return &v }
	for _, tc := range []struct {
		name string
		ptr  *int
		want int
	}{
		{"absent defaults to 30", nil, 30},
		{"zero disables", days(0), 0},
		{"explicit value", days(45), 45},
		{"negative reads as disabled", days(-1), 0},
	} {
		p := &Policy{}
		p.Budgets.RunRetentionDays = tc.ptr
		if got := p.RunRetentionWindow(); got != tc.want {
			t.Fatalf("%s: RunRetentionWindow() = %d, want %d", tc.name, got, tc.want)
		}
	}
}

// TestLoadPolicyRunRetentionDays verifies the yaml field binds through
// LoadPolicy — absent stays nil, an explicit 0 survives as a pointer.
func TestLoadPolicyRunRetentionDays(t *testing.T) {
	root := t.TempDir()
	base := Base(root)
	if err := os.MkdirAll(base, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(base, "policy.yaml"), []byte("schema_version: 1\nbudgets:\n  run_retention_days: 0\n"), 0o644); err != nil {
		t.Fatalf("write policy: %v", err)
	}
	p, err := LoadPolicy(root)
	if err != nil {
		t.Fatalf("LoadPolicy() error = %v", err)
	}
	if p.Budgets.RunRetentionDays == nil || *p.Budgets.RunRetentionDays != 0 {
		t.Fatalf("RunRetentionDays = %v, want pointer to 0", p.Budgets.RunRetentionDays)
	}
	if got := p.RunRetentionWindow(); got != 0 {
		t.Fatalf("RunRetentionWindow() = %d, want 0 (disabled)", got)
	}
}
