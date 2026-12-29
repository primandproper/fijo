package schedule

import (
	"context"
	"slices"

	"github.com/primandproper/platform-go/v16/audit"
	"github.com/primandproper/primitives-go/v3/database"
	platformerrors "github.com/primandproper/primitives-go/v3/errors"
	"github.com/primandproper/primitives-go/v3/identifiers"
	"github.com/primandproper/primitives-go/v3/tenancy"
)

// The resource types the arrangement entries name, beside ResourceSeries and
// ResourceClosure, which the grid's commands name too. A studio's settings are
// one resource whose identifier is the studio's.
const (
	ResourceOffering = "schedule.offering"
	ResourceSettings = "schedule.settings"
)

// ActorOf reads who is making a write off its context: a user's identifier,
// or empty for a write nobody is signed in to make (a seed, a test).
//
// Commands are handed their actor instead. The hooks cannot be, because they
// are called from inside the store, under whatever called it: a handler, an
// import, a seed.
type ActorOf func(ctx context.Context) string

// RecordingHooks writes an audit entry for each of the store's arrangement
// writes, in the studio's scope and on the write's transaction.
//
// Nothing is redacted. An offering, a standing slot and the studio's settings
// are the studio's own arrangements, and a series names its people only by
// identifier; the roster's entries are where a person's details would be, and
// those are hashed there.
type RecordingHooks struct {
	recorder audit.Recorder
	actorOf  ActorOf
}

var _ Hooks = (*RecordingHooks)(nil)

// NewRecordingHooks builds the hooks. actorOf may be nil, in which case every
// entry is unattributed.
func NewRecordingHooks(recorder audit.Recorder, actorOf ActorOf) (*RecordingHooks, error) {
	if recorder == nil {
		return nil, ErrNilRecorder
	}

	if actorOf == nil {
		actorOf = func(context.Context) string { return "" }
	}

	return &RecordingHooks{recorder: recorder, actorOf: actorOf}, nil
}

// AfterSetSettings implements Hooks. It is an update even the first time: a
// studio that has set nothing has the defaults, and before is those.
func (h *RecordingHooks) AfterSetSettings(ctx context.Context, tx database.Tx, scope tenancy.Scope, before, after *Settings) error {
	if before == nil || after == nil {
		return ErrNilInput
	}

	return h.recordUpdate(ctx, tx, scope, ResourceSettings, scope.Owner(), before, after, nil)
}

// AfterCreateOffering implements Hooks.
func (h *RecordingHooks) AfterCreateOffering(ctx context.Context, tx database.Tx, scope tenancy.Scope, offering *Offering) error {
	if offering == nil {
		return ErrNilInput
	}

	return h.record(ctx, tx, scope, ResourceOffering, offering.ID, audit.EventCreated, nil, nil)
}

// AfterUpdateOffering implements Hooks.
func (h *RecordingHooks) AfterUpdateOffering(ctx context.Context, tx database.Tx, scope tenancy.Scope, before, after *Offering) error {
	if before == nil || after == nil {
		return ErrNilInput
	}

	return h.recordUpdate(ctx, tx, scope, ResourceOffering, after.ID, before, after, nil)
}

// AfterArchiveOffering implements Hooks.
func (h *RecordingHooks) AfterArchiveOffering(ctx context.Context, tx database.Tx, scope tenancy.Scope, id string) error {
	return h.record(ctx, tx, scope, ResourceOffering, id, audit.EventArchived, nil, nil)
}

// AfterCreateSeries implements Hooks.
func (h *RecordingHooks) AfterCreateSeries(ctx context.Context, tx database.Tx, scope tenancy.Scope, series *Series) error {
	if series == nil {
		return ErrNilInput
	}

	return h.record(ctx, tx, scope, ResourceSeries, series.ID, audit.EventCreated, nil, nil)
}

// AfterUpdateSeries implements Hooks. The people on a series are compared as
// sets: the store hands back the order they were written in, and reads them
// back in its own.
func (h *RecordingHooks) AfterUpdateSeries(ctx context.Context, tx database.Tx, scope tenancy.Scope, before, after *Series) error {
	if before == nil || after == nil {
		return ErrNilInput
	}

	b, a := *before, *after
	b.Staff, b.Attendees = slices.Sorted(slices.Values(b.Staff)), slices.Sorted(slices.Values(b.Attendees))
	a.Staff, a.Attendees = slices.Sorted(slices.Values(a.Staff)), slices.Sorted(slices.Values(a.Attendees))

	return h.recordUpdate(ctx, tx, scope, ResourceSeries, after.ID, &b, &a, nil)
}

// AfterArchiveSeries implements Hooks.
func (h *RecordingHooks) AfterArchiveSeries(ctx context.Context, tx database.Tx, scope tenancy.Scope, id string) error {
	return h.record(ctx, tx, scope, ResourceSeries, id, audit.EventArchived, nil, nil)
}

// AfterArchiveClosure implements Hooks. Archiving a closure is reopening the
// studio, and its entry names that the way CloseStudio's names closing.
func (h *RecordingHooks) AfterArchiveClosure(ctx context.Context, tx database.Tx, scope tenancy.Scope, id string) error {
	return h.record(ctx, tx, scope, ResourceClosure, id, audit.EventArchived, nil, map[string]string{KeyCommand: CommandReopenStudio})
}

// recordUpdate records the fields an update moved. An update that moved
// nothing but the timestamps records nothing: an owner pressing save on an
// unchanged form is not an event. createdAt is dropped with lastUpdatedAt
// because a studio's first settings are compared against defaults no row
// stamped.
func (h *RecordingHooks) recordUpdate(
	ctx context.Context,
	tx database.Tx,
	scope tenancy.Scope,
	resourceType, id string,
	before, after any,
	metadata map[string]string,
) error {
	changes, err := audit.Diff(before, after)
	if err != nil {
		return platformerrors.Wrap(err, "diffing the update")
	}

	delete(changes, "createdAt")
	delete(changes, "lastUpdatedAt")

	if len(changes) == 0 {
		return nil
	}

	return h.record(ctx, tx, scope, resourceType, id, audit.EventUpdated, changes, metadata)
}

func (h *RecordingHooks) record(
	ctx context.Context,
	tx database.Tx,
	scope tenancy.Scope,
	resourceType, id string,
	event audit.EventType,
	changes map[string]audit.Change,
	metadata map[string]string,
) error {
	actor := audit.Actor{ID: h.actorOf(ctx), Type: audit.ActorUser}
	if actor.ID == "" {
		actor = audit.Actor{ID: audit.ActorUnattributed, Type: audit.ActorSystem}
	}

	return h.recorder.Record(ctx, tx, scope, &audit.Entry{
		ID:           identifiers.New(),
		ResourceType: resourceType,
		ResourceID:   id,
		EventType:    event,
		Actor:        actor,
		Changes:      changes,
		Metadata:     metadata,
	})
}
