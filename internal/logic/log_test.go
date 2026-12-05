package logic

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/robtme/chart-media-manager/pkg/model"
)

func writeLog(t testing.TB, content string) *os.File {
	t.Helper()

	path := filepath.Join(t.TempDir(), "test.log")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = file.Close() })

	return file
}

func TestTailFile(t *testing.T) {
	t.Parallel()

	// Long enough to span several read blocks.
	var b strings.Builder
	for i := range 20000 {
		fmt.Fprintf(&b, "line %d\n", i)
	}

	tests := []struct {
		name    string
		content string
		lines   int
		want    []string
	}{
		{name: "empty", content: "", lines: 5, want: []string{""}},
		{name: "fewer lines than asked", content: "a\nb\n", lines: 5, want: []string{"a", "b", ""}},
		{name: "no trailing newline", content: "a\nb\nc", lines: 2, want: []string{"b", "c"}},
		{name: "across blocks", content: b.String(), lines: 3, want: []string{"line 19998", "line 19999", ""}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := tailFile(writeLog(t, tt.content), tt.lines)
			if err != nil {
				t.Fatal(err)
			}

			gotLines := make([]string, len(got))
			for i, line := range got {
				gotLines[i] = string(line)
			}

			if strings.Join(gotLines, "|") != strings.Join(tt.want, "|") {
				t.Errorf("tailFile() = %q, want %q", gotLines, tt.want)
			}
		})
	}
}

// BenchmarkTailFile mirrors the Logs page: 1000 entries oversampled 10x from a ~10MB log.
func BenchmarkTailFile(b *testing.B) {
	line := `{"level":"info","song":"Through the Fire and Flames","from":"/Users/me/Songs/a","to":"/Users/me/Songs/b","time":"2026-01-04T01:24:00Z","message":"Organizing song"}` + "\n"
	file := writeLog(b, strings.Repeat(line, 10<<20/len(line)))

	for b.Loop() {
		if _, err := tailFile(file, 10000); err != nil {
			b.Fatal(err)
		}
	}
}

func TestFindLogs(t *testing.T) {
	line := func(level string) string { return `{"level":"` + level + `","time":"2026-01-01T00:00:00Z"}` + "\n" }

	tests := []struct {
		name  string
		lines string
		level string
		want  int
	}{
		{name: "newest matches first", lines: line("info") + line("error") + line("info"), level: "error", want: 1},
		{name: "a match in the file's tail", lines: line("error") + strings.Repeat(line("info"), 50), level: "error", want: 1},
		// Reading back further than maxTailLines would find it, which a sparse filter must not do.
		{name: "a match past the read cap", lines: line("error") + strings.Repeat(line("info"), maxTailLines+10), level: "error", want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := writeLog(t, tt.lines).Name()
			s := &Service{logPath: path}

			logs, err := s.FindLogs(context.Background(), &model.LogFilter{Level: tt.level, Limit: 1})
			if err != nil {
				t.Fatal(err)
			}

			if len(logs) != tt.want {
				t.Fatalf("FindLogs returned %d entries, want %d", len(logs), tt.want)
			}
		})
	}
}
