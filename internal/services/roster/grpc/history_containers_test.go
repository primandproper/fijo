package rostergrpc_test

import (
	"context"
	"testing"
	"time"

	"github.com/primandproper/fijo/internal/auth/principal"
	"github.com/primandproper/fijo/internal/bootstrap"
	"github.com/primandproper/fijo/internal/domain/roster"
	"github.com/primandproper/fijo/internal/domain/schedule"
	"github.com/primandproper/fijo/internal/grpc/fijopb"
	rostergrpc "github.com/primandproper/fijo/internal/services/roster/grpc"
	"github.com/primandproper/fijo/internal/testutils/pgclient"
	"github.com/primandproper/fijo/internal/testutils/seed"

	"github.com/primandproper/platform-go/v15/audit"
	"github.com/primandproper/platform-go/v15/identity"
	"github.com/primandproper/primitives-go/v3/database/dialect"
	"github.com/primandproper/primitives-go/v3/testutils/containers/pgtest"

	"github.com/shoenig/test"
	"github.com/shoenig/test/must"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestListHouseholdHistoryAgainstPostgres(t *testing.T) {
	t.Parallel()

	pgtest.Run(t, func(ctx context.Context, pg *pgtest.Instance) {
		client := pgclient.Open(t, ctx, pg)

		casa := seed.Studio(t, ctx, seed.New(t, client), &bootstrap.Studio{
			Username: "maria", EmailAddress: "maria@example.com",
			Password: "a good long password", Name: "Casa de Musica",
		})

		// What the interceptor puts on a request from the owner.
		ctx = principal.With(ctx, &principal.Caller{
			Principal: &identity.Principal{User: casa.User, ActiveAccountID: casa.Account.ID},
		})

		recorder, err := audit.NewRecorder(dialect.Postgres)
		must.NoError(t, err)

		reader, err := audit.NewReader(dialect.Postgres)
		must.NoError(t, err)

		// As serve wires it: the actor read off the request.
		hooks, err := roster.NewRecordingHooks(recorder, func(ctx context.Context) string {
			if caller, ok := principal.FromContext(ctx); ok {
				return caller.UserID()
			}

			return ""
		})
		must.NoError(t, err)

		rosterStore, err := roster.NewSQLStore(roster.WithHooks(hooks))
		must.NoError(t, err)

		scheduleStore, err := schedule.NewSQLStore()
		must.NoError(t, err)

		zones := schedule.ZoneFunc(func(context.Context, string) (*time.Location, error) { return time.UTC, nil })

		server, err := rostergrpc.NewServer(rosterStore, scheduleStore, zones, client, nil, rostergrpc.WithHistory(reader))
		must.NoError(t, err)

		created, err := server.CreateHousehold(ctx, &fijopb.CreateHouseholdRequest{
			Household: &fijopb.Household{Name: "García", Language: fijopb.Language_LANGUAGE_ES},
			Contacts: []*fijopb.NewContact{{Contact: &fijopb.Contact{
				Name: "Lucía García", Email: "lucia@example.com", Relationship: fijopb.Relationship_RELATIONSHIP_GUARDIAN,
			}}},
			Attendees: []*fijopb.Attendee{{Name: "Sofía García"}},
		})
		must.NoError(t, err)

		household := created.GetHousehold()
		must.SliceLen(t, 1, household.GetContacts())

		lucia := household.GetContacts()[0]
		lucia.Email = "lucia.garcia@example.com"

		_, err = server.UpdateContact(ctx, &fijopb.UpdateContactRequest{Contact: lucia})
		must.NoError(t, err)

		_, err = server.ArchiveContact(ctx, &fijopb.ArchiveContactRequest{Id: lucia.GetId()})
		must.NoError(t, err)

		history, err := server.ListHouseholdHistory(ctx, &fijopb.ListHouseholdHistoryRequest{HouseholdId: household.GetId()})
		must.NoError(t, err)

		entries := history.GetEntries()
		must.SliceLen(t, 5, entries, must.Sprint("the household, Lucía and Sofía created; Lucía edited; Lucía archived"))

		t.Run("newest first, and somebody archived is still named", func(t *testing.T) {
			archived := entries[0]
			test.Eq(t, string(audit.EventArchived), archived.GetEventType())
			test.Eq(t, fijopb.HistorySubject_HISTORY_SUBJECT_CONTACT, archived.GetSubject())
			test.Eq(t, "Lucía García", archived.GetSubjectName())

			edited := entries[1]
			test.Eq(t, string(audit.EventUpdated), edited.GetEventType())
			test.SliceContains(t, edited.GetChangedFields(), "email")
		})

		t.Run("one transaction's entries keep the order they were written in", func(t *testing.T) {
			test.Eq(t, fijopb.HistorySubject_HISTORY_SUBJECT_HOUSEHOLD, entries[4].GetSubject(), test.Sprint("the household came first"))
			test.Eq(t, fijopb.HistorySubject_HISTORY_SUBJECT_ATTENDEE, entries[2].GetSubject(), test.Sprint("Sofía came last"))
		})

		t.Run("every entry is the owner's", func(t *testing.T) {
			for _, entry := range entries {
				test.Eq(t, casa.User.ID, entry.GetActorUserId())
			}
		})

		t.Run("a limit keeps the newest", func(t *testing.T) {
			limited, limitErr := server.ListHouseholdHistory(ctx, &fijopb.ListHouseholdHistoryRequest{HouseholdId: household.GetId(), Limit: 2})
			must.NoError(t, limitErr)
			must.SliceLen(t, 2, limited.GetEntries())
			test.Eq(t, entries[0].GetId(), limited.GetEntries()[0].GetId())
		})

		t.Run("another studio's client is not found", func(t *testing.T) {
			_, missingErr := server.ListHouseholdHistory(ctx, &fijopb.ListHouseholdHistoryRequest{HouseholdId: "somebody-elses"})
			test.Eq(t, codes.NotFound, status.Code(missingErr))
		})

		t.Run("without an audit log the method says so", func(t *testing.T) {
			bare, bareErr := rostergrpc.NewServer(rosterStore, scheduleStore, zones, client, nil)
			must.NoError(t, bareErr)

			_, unavailable := bare.ListHouseholdHistory(ctx, &fijopb.ListHouseholdHistoryRequest{HouseholdId: household.GetId()})
			test.Eq(t, codes.Unavailable, status.Code(unavailable))
		})
	})
}
