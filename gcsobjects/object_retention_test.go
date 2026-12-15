package gcsobjects

import (
	"encoding/json/v2"
	"errors"
	"net/http"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"cloud.google.com/go/storage"
	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/temporal"
	storageapi "google.golang.org/api/storage/v1"
)

func TestLockedGCSRetentionBindsObservedGenerationAndNeverShortens(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		before      *storageapi.ObjectRetention
		after       *storageapi.ObjectRetention
		name        string
		patchStatus int
		wantUpdates int64
		refuse      bool
	}{
		{name: "first lock", after: gcsRetentionFixture(lockedGCSObjectRetention, "2027-01-01T00:00:00Z"), wantUpdates: 1},
		{name: "extend existing lock", before: gcsRetentionFixture(lockedGCSObjectRetention, "2026-12-31T00:00:00Z"), after: gcsRetentionFixture(lockedGCSObjectRetention, "2027-01-01T00:00:00Z"), wantUpdates: 1},
		{name: "longer lock is preserved", before: gcsRetentionFixture(lockedGCSObjectRetention, "2027-02-01T00:00:00Z")},
		{name: "unlocked object refuses override", before: gcsRetentionFixture("Unlocked", "2027-02-01T00:00:00Z"), refuse: true},
		{name: "provider response must confirm a sufficient lock", after: gcsRetentionFixture(lockedGCSObjectRetention, "2026-12-31T00:00:00Z"), wantUpdates: 1, refuse: true},
		{name: "concurrent metadata change refuses stale lock", patchStatus: http.StatusPreconditionFailed, wantUpdates: 1, refuse: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var updates atomic.Int64
			client := gcsPublicReadFuzzClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Query().Get("generation") != strconv.FormatInt(gcsProviderGeneration, 10) {
					t.Errorf("generation = %q, want %d", r.URL.Query().Get("generation"), gcsProviderGeneration)
				}
				switch r.Method {
				case http.MethodGet:
					writeProviderJSON(t, w, gcsRetainedObjectFixture(tc.before))
				case http.MethodPatch:
					updates.Add(1)
					verifyGCSRetentionPatch(t, r)
					if tc.patchStatus != 0 {
						w.WriteHeader(tc.patchStatus)
						return
					}
					writeProviderJSON(t, w, gcsRetainedObjectFixture(tc.after))
				default:
					t.Errorf("unexpected provider method %q", r.Method)
					w.WriteHeader(http.StatusMethodNotAllowed)
				}
			}))
			first := time.Unix(0, gcsProviderInstantNanos).UTC()
			metadata, err := metadataFromGCSAttrs(&storage.ObjectAttrs{
				Bucket: gcsProviderBucketText, Name: gcsProviderObjectText, Generation: gcsProviderGeneration,
				Created: first, Updated: first, ContentType: gcsProviderMediaTypeText,
			})
			if err != nil {
				t.Fatal(err)
			}
			until, err := temporal.NewInstant(time.Date(2027, time.January, 1, 0, 0, 0, 0, time.UTC))
			if err != nil {
				t.Fatal(err)
			}
			locked, err := LockGCSObjectRetention(t.Context(), client, GCSObjectRetentionRequest{Object: metadata, RetainUntil: until})
			if tc.refuse {
				if !errors.Is(err, core.ErrObjectStoreConflict) || locked.Validate() == nil {
					t.Fatalf("retention = (%+v, %v), want no proof and conflict", locked, err)
				}
			} else {
				order, orderErr := locked.RetainUntil().Compare(until)
				if err != nil || orderErr != nil || order == core.ComparisonLess || locked.Metadata().Generation() != metadata.Generation() {
					t.Fatalf("retention = (%+v, %v), want exact generation and at least the requested deadline", locked, err)
				}
			}
			if got := updates.Load(); got != tc.wantUpdates {
				t.Fatalf("provider updates = %d, want %d", got, tc.wantUpdates)
			}
		})
	}
}

func gcsRetentionFixture(mode, until string) *storageapi.ObjectRetention {
	return &storageapi.ObjectRetention{Mode: mode, RetainUntilTime: until}
}

func gcsRetainedObjectFixture(retention *storageapi.ObjectRetention) storageapi.Object {
	at := time.Unix(0, gcsProviderInstantNanos).UTC().Format(time.RFC3339Nano)
	return storageapi.Object{Bucket: gcsProviderBucketText, Name: gcsProviderObjectText, Generation: gcsProviderGeneration,
		Metageneration: 8, ContentType: gcsProviderMediaTypeText, TimeCreated: at, Updated: at, Crc32c: "AAAAAA==", Retention: retention}
}

func verifyGCSRetentionPatch(t *testing.T, request *http.Request) {
	t.Helper()
	query := request.URL.Query()
	if query.Get("ifGenerationMatch") != strconv.FormatInt(gcsProviderGeneration, 10) || query.Get("ifMetagenerationMatch") != "8" ||
		query.Has("overrideUnlockedRetention") {
		t.Errorf("provider retention preconditions = %v", query)
	}
	var object storageapi.Object
	if err := json.UnmarshalRead(request.Body, &object); err != nil || object.Retention == nil ||
		object.Retention.Mode != lockedGCSObjectRetention || object.Retention.RetainUntilTime != "2027-01-01T00:00:00Z" {
		t.Errorf("provider lock payload = %+v, %v", object.Retention, err)
	}
}

func TestMissingObjectAttributesCannotProveRetentionOrPublicRead(t *testing.T) {
	t.Parallel()
	held, enough, err := observedGCSObjectRetention(GCSObjectRetentionRequest{}, nil)
	if enough || held.Validate() == nil || !errors.Is(err, core.ErrObjectStoreContract) || !errors.Is(err, core.ErrObjectStoreConflict) {
		t.Fatalf("missing retention metadata = (%v,%v,%v), want no grant, contract error and conflict", held, enough, err)
	}
	metadata, err := publicReadMetadata(GCSObjectPublicReadRequest{}, nil)
	if metadata.Validate() == nil || !errors.Is(err, core.ErrObjectStoreContract) {
		t.Fatalf("missing public metadata = (%v,%v), want no metadata and contract error", metadata, err)
	}
}
