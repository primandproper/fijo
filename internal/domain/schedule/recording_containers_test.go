package schedule_test

import (
	"context"
	"testing"
	"time"

	"github.com/primandproper/fijo/internal/bootstrap"
	"github.com/primandproper/fijo/internal/domain/schedule"
	"github.com/primandproper/fijo/internal/testutils/pgclient"
	"github.com/primandproper/fijo/internal/testutils/seed"

	"github.com/primandproper/platform-go/v16/audit"
	"github.com/primandproper/primitives-go/v3/database"
	"github.com/primandproper/primitives-go/v3/database/dialect"
	"github.com/primandproper/primitives-go/v3/tenancy"
	"github.com/primandproper/primitives-go/v3/testutils/containers/pgtest"

	"github.com/shoenig/test"
	"github.com/shoenig/test/must"
)

func TestRecordingHooksAgainstPostgres(t *testing.T) {
	t.Parallel()

	pgtest.Run(t, func(ctx context.Context, pg *pgtest.Instance) {
		client := pgclient.Open(t, ctx, pg)

		casa := seed.Studio(t, ctx, seed.New(t, client), &bootstrap.Studio{
			Username: "maria", EmailAddress: "maria@example.com",
			Password: "a good long password", Name: "Casa de Musica", TimeZone: "US/Central",
		})
		scope := tenancy.Of(casa.Account.ID)
		sofia := seed.Attendee(t, ctx, client, scope, "Sofia")
		mateo := seed.Attendee(t, ctx, client, scope, "Mateo")

		recorder, err := audit.NewRecorder(dialect.Postgres)
		must.NoError(t, err)

		reader, err := audit.NewReader(dialect.Postgres)
		must.NoError(t, err)

		hooks, err := schedule.NewRecordingHooks(recorder, func(context.Context) string { return casa.User.ID })
		must.NoError(t, err)

		store, err := schedule.NewSQLStore(schedule.WithHooks(hooks))
		must.NoError(t, err)

		write := func(t *testing.T, fn func(tx database.Tx) error) {
			t.Helper()
			must.NoError(t, client.WithTransaction(ctx, fn))
		}

		history := func(t *testing.T, resourceType, id string) []*audit.Entry {
			t.Helper()

			found, listErr := reader.List(ctx, client.Reader(), scope, &audit.Query{ResourceType: resourceType, ResourceID: id}, nil)
			must.NoError(t, listErr)

			return found.Data
		}

		var (
			offering *schedule.Offering
			series   *schedule.Series
		)

		write(t, func(tx database.Tx) error {
			var createErr error

			if offering, createErr = store.CreateOffering(ctx, tx, scope, &schedule.Offering{
				NameEN: "Piano lesson", NameES: "Clase de piano", Kind: schedule.KindSingle,
				Duration: 30 * time.Minute, ListPrice: 4000,
			}); createErr != nil {
				return createErr
			}

			series, createErr = store.CreateSeries(ctx, tx, scope, &schedule.Series{
				OfferingID: offering.ID, Weekday: time.Tuesday, StartTime: schedule.ClockTime{Hour: 16},
				IntervalWeeks: 1, StartsOn: schedule.Date{Year: 2026, Month: time.November, Day: 3},
				Staff: []string{casa.User.ID}, Attendees: []string{sofia, mateo},
			})

			return createErr
		})

		t.Run("a creation names who made it", func(t *testing.T) {
			for resourceType, id := range map[string]string{schedule.ResourceOffering: offering.ID, schedule.ResourceSeries: series.ID} {
				entries := history(t, resourceType, id)
				must.SliceLen(t, 1, entries, must.Sprint(resourceType))

				test.Eq(t, audit.EventCreated, entries[0].EventType)
				test.Eq(t, casa.User.ID, entries[0].Actor.ID)
			}
		})

		t.Run("an update records the fields it moved", func(t *testing.T) {
			write(t, func(tx database.Tx) error {
				changed := *offering
				changed.ListPrice = 4500

				_, updateErr := store.UpdateOffering(ctx, tx, scope, &changed)

				return updateErr
			})

			entries := history(t, schedule.ResourceOffering, offering.ID)
			must.SliceLen(t, 2, entries)

			update := updateIn(entries)
			must.NotNil(t, update)
			test.MapLen(t, 1, update.Changes, test.Sprint("only the price moved"))
			must.MapContainsKey(t, update.Changes, "listPrice")
		})

		t.Run("a series's people are compared as a set", func(t *testing.T) {
			write(t, func(tx database.Tx) error {
				same := *series
				same.Attendees = []string{mateo, sofia}

				_, updateErr := store.UpdateSeries(ctx, tx, scope, &same)

				return updateErr
			})

			test.SliceLen(t, 1, history(t, schedule.ResourceSeries, series.ID), test.Sprint("the same two, the other way round, is no change"))

			write(t, func(tx database.Tx) error {
				moved := *series
				moved.Weekday = time.Thursday
				moved.Attendees = []string{sofia}

				_, updateErr := store.UpdateSeries(ctx, tx, scope, &moved)

				return updateErr
			})

			entries := history(t, schedule.ResourceSeries, series.ID)
			must.SliceLen(t, 2, entries)

			update := updateIn(entries)
			must.NotNil(t, update)
			test.MapLen(t, 2, update.Changes)
			must.MapContainsKeys(t, update.Changes, []string{"weekday", "attendees"})
		})

		t.Run("a studio's first settings are an update from the defaults", func(t *testing.T) {
			write(t, func(tx database.Tx) error {
				_, setErr := store.SetSettings(ctx, tx, scope, &schedule.Settings{NoticeWindow: 48 * time.Hour, HorizonWeeks: 8})

				return setErr
			})

			entries := history(t, schedule.ResourceSettings, casa.Account.ID)
			must.SliceLen(t, 1, entries)

			test.Eq(t, audit.EventUpdated, entries[0].EventType)
			test.MapLen(t, 1, entries[0].Changes, test.Sprint("the horizon was already the default"))
			must.MapContainsKey(t, entries[0].Changes, "noticeWindow")
		})

		t.Run("archiving records the archive", func(t *testing.T) {
			write(t, func(tx database.Tx) error {
				if archiveErr := store.ArchiveSeries(ctx, tx, scope, series.ID); archiveErr != nil {
					return archiveErr
				}

				return store.ArchiveOffering(ctx, tx, scope, offering.ID)
			})

			for resourceType, id := range map[string]string{schedule.ResourceOffering: offering.ID, schedule.ResourceSeries: series.ID} {
				entries := history(t, resourceType, id)
				must.SliceLen(t, 3, entries, must.Sprint(resourceType))
				test.Eq(t, audit.EventArchived, entries[len(entries)-1].EventType, test.Sprint("the latest of them"))
			}
		})

		t.Run("reopening the studio is recorded as the command it is", func(t *testing.T) {
			var closure *schedule.Closure

			write(t, func(tx database.Tx) error {
				var createErr error

				closure, createErr = store.CreateClosure(ctx, tx, scope, &schedule.Closure{
					StartsOn: schedule.Date{Year: 2026, Month: time.December, Day: 24},
					EndsOn:   schedule.Date{Year: 2026, Month: time.December, Day: 26},
					Reason:   "Christmas",
				})

				return createErr
			})

			test.SliceEmpty(t, history(t, schedule.ResourceClosure, closure.ID), test.Sprint("closing is CloseStudio's to record"))

			write(t, func(tx database.Tx) error {
				return store.ArchiveClosure(ctx, tx, scope, closure.ID)
			})

			entries := history(t, schedule.ResourceClosure, closure.ID)
			must.SliceLen(t, 1, entries)
			test.Eq(t, audit.EventArchived, entries[0].EventType)
			test.Eq(t, schedule.CommandReopenStudio, entries[0].Metadata[schedule.KeyCommand])
		})

		t.Run("a write whose hook fails is not made", func(t *testing.T) {
			failing, hookErr := schedule.NewRecordingHooks(failingRecorder{}, nil)
			must.NoError(t, hookErr)

			broken, storeErr := schedule.NewSQLStore(schedule.WithHooks(failing))
			must.NoError(t, storeErr)

			writeErr := client.WithTransaction(ctx, func(tx database.Tx) error {
				_, createErr := broken.CreateOffering(ctx, tx, scope, &schedule.Offering{
					NameEN: "Never", NameES: "Nunca", Kind: schedule.KindSingle, Duration: 30 * time.Minute,
				})

				return createErr
			})
			test.Error(t, writeErr)

			offerings, listErr := store.ListOfferings(ctx, client.Reader(), scope, true)
			must.NoError(t, listErr)

			for _, o := range offerings {
				test.NotEq(t, "Never", o.NameEN)
			}
		})
	})
}

// updateIn is the update among a resource's entries.
func updateIn(entries []*audit.Entry) *audit.Entry {
	for _, entry := range entries {
		if entry.EventType == audit.EventUpdated {
			return entry
		}
	}

	return nil
}

// failingRecorder refuses every entry, as an audit log that cannot be written
// to would.
type failingRecorder struct{}

func (failingRecorder) Record(context.Context, database.Tx, tenancy.Scope, ...*audit.Entry) error {
	return audit.ErrEmptyActor
}
