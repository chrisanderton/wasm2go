package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestInterruptibleModule(t *testing.T) {
	// (module (import "h" "ack" (func)) (func (export "spin") call 0 (loop br 0))
	//         (func (export "ok")))
	const wasm = "\x00asm\x01\x00\x00\x00" +
		"\x01\x04\x01\x60\x00\x00" +
		"\x02\x09\x01\x01h\x03ack\x00\x00" +
		"\x03\x03\x02\x00\x00" +
		"\x07\x0d\x02\x04spin\x00\x01\x02ok\x00\x02" +
		"\x0a\x0e\x02\x09\x00\x10\x00\x03\x40\x0c\x00\x0b\x0b\x02\x00\x0b"
	oldFlag, oldPkg := *interruptible, *pkg
	t.Cleanup(func() { *interruptible, *pkg = oldFlag, oldPkg })
	*pkg = "guest"
	var src bytes.Buffer
	*interruptible = false
	if err := translate(strings.NewReader(wasm), &src); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(src.Bytes(), []byte("Interrupt")) {
		t.Fatal("default generation contains interruption code")
	}
	src.Reset()
	*interruptible = true
	if err := translate(strings.NewReader(wasm), &src); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for name, data := range map[string]string{
		"go.mod": "module guest\n\ngo 1.26\n", "guest.go": src.String(), "guest_test.go": interruptTest,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.CommandContext(t.Context(), "go", "test", "-count=1", "-timeout=20s", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generated module: %v\n%s", err, out)
	}
}

const interruptTest = `package guest
import "testing"

type entered chan struct{}
func (e entered) Xack() { close(e) }

func TestInterrupt(t *testing.T) {
	ready := make(entered)
	m := New(ready)
	done := make(chan any, 1)
	go func() {
		defer func(){ done <- recover() }()
		m.Xspin()
	}()
	<-ready
	m.Interrupt()
	if got := <-done; got == nil {
		t.Fatal("loop returned normally")
	} else if _, ok := got.(Interrupted); !ok {
		t.Fatalf("loop panic = %T, want Interrupted", got)
	}
	New(make(entered)).Xok()
	defer func() {
		if got := recover(); got == nil {
			t.Fatal("call on interrupted module returned normally")
		} else if _, ok := got.(Interrupted); !ok {
			t.Fatalf("entry panic = %T, want Interrupted", got)
		}
	}()
	m.Xok()
}
`
