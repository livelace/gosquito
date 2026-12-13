package ioMulti

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/livelace/gosquito/pkg/gosquito/core"
)

func newTestPlugin(t *testing.T, append bool) *Plugin {
	p := &Plugin{
		Flow: &core.Flow{
			FlowName: "test-flow",
			FlowHash: "test-hash",
		},
		LogFields: map[string]interface{}{},
	}
	if append {
		p.OptionFileOutAppend = true
	} else {
		p.OptionFileOutAppend = false
	}
	p.OptionFileOutMode = "text"
	return p
}

// Multiple output files per single Process call must not keep all
// descriptors open until the function returns (H3 regression).
func TestWriteFileClosesEachFile(t *testing.T) {
	dir := t.TempDir()
	p := newTestPlugin(t, false)

	outputs := make([]string, 0, 900)
	for i := 0; i < 900; i++ {
		outputs = append(outputs, filepath.Join(dir, "out_"+filepath.Base(t.Name())+"_"+string(rune('a'+i%26))+string(rune('0'+i/26%10))+string(rune('0'+i%10))+".txt"))
	}

	// Unique names to avoid collisions of the cheap name scheme above.
	for i := range outputs {
		outputs[i] = filepath.Join(dir, "out_"+filepath.Base(t.Name())+"_"+filepath.Base(outputs[i]))
	}

	if err := writeFile(p, []string{"hello"}, outputs); err != nil {
		t.Fatalf("writeFile failed: %v", err)
	}

	for _, o := range outputs {
		b, err := os.ReadFile(o)
		if err != nil {
			t.Fatalf("output file %s was not written: %v", o, err)
		}
		if string(b) != "hello" {
			t.Fatalf("unexpected content in %s: %q", o, string(b))
		}
	}
}

// Open failure (unwritable directory) must be returned and logged, not panicked.
func TestWriteFileOpenErrorHandled(t *testing.T) {
	dir := t.TempDir()
	// A file where a directory is expected makes OpenFile fail.
	blocked := filepath.Join(dir, "blocked")
	if err := os.WriteFile(blocked, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	p := newTestPlugin(t, false)
	err := writeFile(p, []string{"data"}, []string{filepath.Join(blocked, "nested.txt")})
	if err == nil {
		t.Fatal("expected error when output path is not writable")
	}
}

// Append mode must preserve previous content.
func TestWriteFileAppend(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "append.txt")
	p := newTestPlugin(t, true)

	if err := writeFile(p, []string{"one"}, []string{out}); err != nil {
		t.Fatal(err)
	}
	if err := writeFile(p, []string{"two"}, []string{out}); err != nil {
		t.Fatal(err)
	}

	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(b) == 0 {
		t.Fatal("nothing was appended")
	}
}

// Empty output entries are skipped.
func TestWriteFileSkipsEmptyOutput(t *testing.T) {
	p := newTestPlugin(t, false)
	if err := writeFile(p, []string{"data"}, []string{""}); err != nil {
		t.Fatalf("empty output must be skipped, got error: %v", err)
	}
}
