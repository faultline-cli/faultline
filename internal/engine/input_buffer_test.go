package engine

import (
	"bytes"
	"reflect"
	"testing"
)

func TestOwnedBufferMatchesReaderAndNormalizedLines(t *testing.T) {
	eng := New(Options{PlaybookDir: repoPlaybookDir(nil), BayesEnabled: true})
	for _, raw := range []string{
		"/bin/sh: tool: command not found\n",
		"\x1b[31m2026-12-10T12:34:56z ERROR /tmp/random/tool: command not found\x1b[0m\r\n\n",
		"\tError  /private/var/folders/random/tool  failed\n  2026/12/10 12:34:56  build progress\n",
		"unknown progress\n\n00000000-0000-0000-0000-000000000000\n",
		"",
	} {
		data := []byte(raw)
		reader, rerr := eng.AnalyzeReader(bytes.NewReader(data))
		owned, oerr := eng.AnalyzeBytes(data)
		if rerr != oerr || !reflect.DeepEqual(reader, owned) {
			t.Fatalf("owned input changed analysis for %q: %v vs %v", raw, rerr, oerr)
		}
		for _, line := range linesFromLog(data) {
			if line.Normalized != NormalizeLine(line.Original) {
				t.Fatalf("canonical line was not normalized equivalently: %#v", line)
			}
		}
	}
}
