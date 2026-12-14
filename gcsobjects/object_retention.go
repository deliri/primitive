package gcsobjects

import (
	"context"
	"errors"

	"cloud.google.com/go/storage"
	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/temporal"
)

const lockedGCSObjectRetention = "Locked"

// GCSObjectRetentionRequest binds a deadline to previously observed metadata.
type GCSObjectRetentionRequest struct {
	Object      GCSObjectMetadata
	RetainUntil temporal.Instant
}

func (r GCSObjectRetentionRequest) Validate() error {
	if err := errors.Join(r.Object.Validate(), r.RetainUntil.Validate()); err != nil {
		return errors.Join(core.ErrObjectStoreContract, err)
	}
	return nil
}

// GCSLockedObject is provider-confirmed protection for one exact generation.
type GCSLockedObject struct {
	object      GCSObjectMetadata
	retainUntil temporal.Instant
}

func (p GCSLockedObject) Validate() error {
	return (GCSObjectRetentionRequest{Object: p.object, RetainUntil: p.retainUntil}).Validate()
}

func (p GCSLockedObject) Metadata() GCSObjectMetadata   { return p.object }
func (p GCSLockedObject) RetainUntil() temporal.Instant { return p.retainUntil }

// LockGCSObjectRetention establishes or extends locked retention on an
// already-observed object generation. A metageneration precondition prevents
// a concurrent update from invalidating the observation that authorized it.
func LockGCSObjectRetention(ctx context.Context, client *GCSClient, request GCSObjectRetentionRequest) (GCSLockedObject, error) {
	if err := errors.Join(validateGCSCall(ctx, client), request.Validate()); err != nil {
		return GCSLockedObject{}, err
	}
	generation, err := request.Object.Generation().Int64()
	if err != nil {
		return GCSLockedObject{}, err
	}
	object := client.client.Bucket(request.Object.Bucket().String()).Object(request.Object.Name().String()).Generation(generation)
	current, err := object.Attrs(ctx)
	if err != nil {
		return GCSLockedObject{}, projectGCSError(err, core.ErrObjectStoreSource)
	}
	if current == nil {
		return GCSLockedObject{}, errors.Join(core.ErrObjectStoreConflict, core.ErrObjectStoreContract)
	}
	retained, enough, err := observedGCSObjectRetention(request, current)
	if err != nil || enough {
		return retained, err
	}
	return extendLockedRetention(ctx, object.If(storage.Conditions{
		GenerationMatch: generation, MetagenerationMatch: current.Metageneration,
	}), request)
}

func extendLockedRetention(ctx context.Context, object *storage.ObjectHandle, request GCSObjectRetentionRequest) (GCSLockedObject, error) {
	until, err := request.RetainUntil.Time()
	if err != nil {
		return GCSLockedObject{}, err
	}
	protected, err := object.Update(ctx, storage.ObjectAttrsToUpdate{
		Retention: &storage.ObjectRetention{Mode: lockedGCSObjectRetention, RetainUntil: until},
	})
	if err != nil {
		return GCSLockedObject{}, projectGCSError(err, core.ErrObjectStoreDestination)
	}
	retained, enough, err := observedGCSObjectRetention(request, protected)
	if err != nil || !enough {
		return GCSLockedObject{}, errors.Join(core.ErrObjectStoreConflict, err)
	}
	return retained, nil
}

func observedGCSObjectRetention(request GCSObjectRetentionRequest, attrs *storage.ObjectAttrs) (GCSLockedObject, bool, error) {
	metadata, err := metadataFromGCSAttrs(attrs)
	if err != nil || attrs == nil || !sameListedGCSObject(request.Object, metadata) || attrs.Metageneration <= 0 {
		return GCSLockedObject{}, false, errors.Join(core.ErrObjectStoreConflict, err)
	}
	if attrs.Retention == nil {
		return GCSLockedObject{}, false, nil
	}
	if attrs.Retention.Mode != lockedGCSObjectRetention {
		return GCSLockedObject{}, false, core.ErrObjectStoreConflict
	}
	until, err := temporal.NewInstant(attrs.Retention.RetainUntil)
	if err != nil {
		return GCSLockedObject{}, false, errors.Join(core.ErrObjectStoreContract, err)
	}
	order, err := until.Compare(request.RetainUntil)
	if err != nil || order == core.ComparisonLess {
		return GCSLockedObject{}, false, err
	}
	result := GCSLockedObject{object: metadata, retainUntil: until}
	return result, true, result.Validate()
}
