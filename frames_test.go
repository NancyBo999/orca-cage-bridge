package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
)

func TestAtomicPartialAndConcurrentSDKMessages(t *testing.T) {
	var out bytes.Buffer
	sdk := &frameWriter{dst: &out}
	guest := &frameOutput{emit: sdk.send}
	line := `{"type":"assistant","content":"` + strings.Repeat("图", 128*1024) + `"}`
	// Inject a denial after the first chunk and again during the stream.
	if _, err := guest.Write([]byte(line[:311])); err != nil {
		t.Fatal(err)
	}
	if out.Len() != 0 {
		t.Fatal("partial frame released")
	}
	if err := sdk.reply("one", "declined"); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 80; i++ {
			if err := sdk.reply("two", "declined"); err != nil {
				t.Error(err)
			}
		}
	}()
	if _, err := guest.Write([]byte(line[311:] + "\n" + line + "\n" + line + "\n")); err != nil {
		t.Fatal(err)
	}
	wg.Wait()
	sdk.close()
	if !errors.Is(sdk.reply("late", "late"), io.ErrClosedPipe) {
		t.Fatal("late write")
	}
	lines := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
	num := 0
	for _, l := range lines {
		if !json.Valid([]byte(l)) {
			t.Fatal("interleaved frames")
		}
		if l == line {
			num++
		}
	}
	if len(lines) != 84 || num != 3 {
		t.Fatalf("missing frames %d %d", len(lines), num)
	}
}
