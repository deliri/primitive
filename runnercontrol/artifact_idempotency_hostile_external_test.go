package runnercontrol_test

import (
	"testing"

	"github.com/deliri/primitive/v2027/core"
	"github.com/deliri/primitive/v2027/runnercontrol"
	"github.com/deliri/primitive/v2027/runprotocol"
)

// Two artifacts of one run may hold the same bytes. Replaying one chunk must
// answer that chunk; it must never answer another artifact's chunk.
func TestArtifactChunkIdempotencyKeySeparatesEqualContent(t *testing.T) {
	t.Parallel()
	_, base := artifactFixture(t, []byte("identical content"))
	key := func(chunk runnercontrol.ArtifactChunk) string {
		t.Helper()
		value, err := chunk.IdempotencyKey()
		if err != nil {
			t.Fatalf("ArtifactChunk.IdempotencyKey() error = %v, want nil", err)
		}
		return value.String()
	}
	baseKey := key(base)
	for _, row := range []struct {
		name     string
		mutate   func(*runnercontrol.ArtifactChunk)
		wantSame bool
	}{
		{name: "neutral/replayed chunk keeps its key", mutate: func(*runnercontrol.ArtifactChunk) {}, wantSame: true},
		{name: "hostile/another path with the same bytes", mutate: func(c *runnercontrol.ArtifactChunk) {
			path, err := runprotocol.ParseSourcePath("experiments/stderr.jsonl")
			if err != nil {
				t.Fatal(err)
			}
			c.Entry.Path = path
		}},
		{name: "hostile/another kind with the same bytes", mutate: func(c *runnercontrol.ArtifactChunk) { c.Entry.Kind = runnercontrol.ArtifactStderr }},
		{name: "hostile/run artifact with the same bytes as an experiment artifact", mutate: func(c *runnercontrol.ArtifactChunk) { c.Entry.Experiment = nil }},
		{name: "positive/another manifest", mutate: func(c *runnercontrol.ArtifactChunk) { c.ManifestDigest = core.SHA256Of([]byte("another manifest")) }},
	} {
		t.Run(row.name, func(t *testing.T) {
			chunk := base
			row.mutate(&chunk)
			if got := key(chunk) == baseKey; got != row.wantSame {
				t.Fatalf("key %q equals %q = %t, want %t", key(chunk), baseKey, got, row.wantSame)
			}
		})
	}
}
