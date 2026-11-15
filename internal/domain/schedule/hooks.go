package schedule

import (
	"context"

	"github.com/primandproper/primitives-go/v2/database"
	"github.com/primandproper/primitives-go/v2/tenancy"
)

// Hooks are told about the store's writes that set up a studio's
// arrangements — its settings, its offerings, its standing slots, and the end
// of a closure — on the write's own transaction, after it succeeded. An error
// from a hook fails the write, so a hook that records the write cannot leave
// it unrecorded.
//
// The store's other writes have no hook, because each is already recorded or
// is not an act: an occurrence's transitions, ending a series and closing the
// studio are Commands, which write their own entry with the why that only they
// know, so a hook would record each of them twice; and what the materializer
// writes is the rules being followed, not somebody deciding something.
//
// An update's hook gets the row before and after.
//
// RecordingHooks implements every method, so a write given a hook later is a
// method added here, and RecordingHooks fails to compile until somebody
// decides what it records.
type Hooks interface {
	AfterSetSettings(ctx context.Context, tx database.Tx, scope tenancy.Scope, before, after *Settings) error

	AfterCreateOffering(ctx context.Context, tx database.Tx, scope tenancy.Scope, offering *Offering) error
	AfterUpdateOffering(ctx context.Context, tx database.Tx, scope tenancy.Scope, before, after *Offering) error
	AfterArchiveOffering(ctx context.Context, tx database.Tx, scope tenancy.Scope, id string) error

	AfterCreateSeries(ctx context.Context, tx database.Tx, scope tenancy.Scope, series *Series) error
	AfterUpdateSeries(ctx context.Context, tx database.Tx, scope tenancy.Scope, before, after *Series) error
	AfterArchiveSeries(ctx context.Context, tx database.Tx, scope tenancy.Scope, id string) error

	AfterArchiveClosure(ctx context.Context, tx database.Tx, scope tenancy.Scope, id string) error
}

// NoopHooks are the Hooks of a store built without any: they do nothing.
type NoopHooks struct{}

var _ Hooks = NoopHooks{}

// AfterSetSettings implements Hooks.
func (NoopHooks) AfterSetSettings(context.Context, database.Tx, tenancy.Scope, *Settings, *Settings) error {
	return nil
}

// AfterCreateOffering implements Hooks.
func (NoopHooks) AfterCreateOffering(context.Context, database.Tx, tenancy.Scope, *Offering) error {
	return nil
}

// AfterUpdateOffering implements Hooks.
func (NoopHooks) AfterUpdateOffering(context.Context, database.Tx, tenancy.Scope, *Offering, *Offering) error {
	return nil
}

// AfterArchiveOffering implements Hooks.
func (NoopHooks) AfterArchiveOffering(context.Context, database.Tx, tenancy.Scope, string) error {
	return nil
}

// AfterCreateSeries implements Hooks.
func (NoopHooks) AfterCreateSeries(context.Context, database.Tx, tenancy.Scope, *Series) error {
	return nil
}

// AfterUpdateSeries implements Hooks.
func (NoopHooks) AfterUpdateSeries(context.Context, database.Tx, tenancy.Scope, *Series, *Series) error {
	return nil
}

// AfterArchiveSeries implements Hooks.
func (NoopHooks) AfterArchiveSeries(context.Context, database.Tx, tenancy.Scope, string) error {
	return nil
}

// AfterArchiveClosure implements Hooks.
func (NoopHooks) AfterArchiveClosure(context.Context, database.Tx, tenancy.Scope, string) error {
	return nil
}

// WithHooks installs the hooks the store's arrangement writes call. A nil
// leaves NoopHooks.
func WithHooks(hooks Hooks) Option {
	return func(s *SQLStore) {
		if hooks != nil {
			s.hooks = hooks
		}
	}
}
