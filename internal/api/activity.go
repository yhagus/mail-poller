package api

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/yhagus/mail-poller/internal/store"
)

// Who acted, as the Activity log names them.
const (
	actorAdministrator = "administrator"
	actorClient        = "client"
)

// outcomeOK is the outcome of an action that succeeded. Any other outcome is the
// error code the caller got.
const outcomeOK = "ok"

// The page size of the Activity log.
const (
	defaultActivityLimit = 50
	maxActivityLimit     = 200
)

// activity is the Activity log entry of a request that is still running. A handler
// adds what only it knows; record fills in the rest.
//
// Entries never hold a secret, a Bookmark, an OTP, an OTP pattern, a link, or any
// part of a Message.
type activity struct {
	entry store.ActivityEntry
}

type activityKey struct{}

// activityOf returns the entry of the request that a handler wrapped by record is
// answering. It panics in any other handler.
func activityOf(r *http.Request) *activity {
	return r.Context().Value(activityKey{}).(*activity)
}

// setClient names the Client that acts, or that the administrator acts on. It must
// be a Client that exists: rejected credentials can hold a secret in the wrong field.
func (a *activity) setClient(id store.ClientID, name string) {
	a.entry.ClientID, a.entry.ClientName = id, name
}

// setMailbox names the Mailbox the action is about.
func (a *activity) setMailbox(name string) {
	a.entry.Mailbox = name
}

// setFilter adds a filter the action used, such as a Poll's recipient or timeout.
// An empty string means that the filter wasn't used and isn't added.
func (a *activity) setFilter(name string, value any) {
	if value == "" {
		return
	}
	if a.entry.Filters == nil {
		a.entry.Filters = make(map[string]any)
	}
	a.entry.Filters[name] = value
}

// record wraps next so that each request to it creates one entry in the Activity
// log when it ends, also when the caller has left by then. next adds the Client,
// Mailbox and filters through activityOf.
func (a *API) record(actor, action string, next handler) handler {
	return func(w http.ResponseWriter, r *http.Request) error {
		act := &activity{entry: store.ActivityEntry{
			Actor:         actor,
			Action:        action,
			Outcome:       errInternal.code, // Stays when next panics.
			SourceAddress: a.sourceAddr(r).String(),
		}}
		startedAt := a.now()
		defer func() {
			act.entry.EndedAt = a.now()
			act.entry.Duration = act.entry.EndedAt.Sub(startedAt)
			a.saveActivity(r.Context(), act.entry)
		}()

		err := next(w, r.WithContext(context.WithValue(r.Context(), activityKey{}, act)))
		act.entry.Outcome = outcomeOK
		if err != nil {
			act.entry.Outcome = visibleError(r.Context(), err).code
		}
		return err
	}
}

// saveActivity saves entry even when ctx has ended. A failure goes to the console
// only, because the action itself is already done.
func (a *API) saveActivity(ctx context.Context, entry store.ActivityEntry) {
	ctx = context.WithoutCancel(ctx)
	if err := a.store.AddActivity(ctx, entry); err != nil {
		a.logger.ErrorContext(ctx, "Activity log entry not saved", "action", entry.Action, "outcome", entry.Outcome, "error", err)
	}
}

// adminAction wraps a management endpoint whose use the Activity log records. A
// request without a valid session is refused and not recorded.
func (a *API) adminAction(action string, next func(http.ResponseWriter, *http.Request, session) error) handler {
	return a.requireSession(func(w http.ResponseWriter, r *http.Request, s session) error {
		withSession := func(w http.ResponseWriter, r *http.Request) error { return next(w, r, s) }
		return a.record(actorAdministrator, action, withSession)(w, r)
	})
}

// activityEntry is one entry of the Activity log in a response.
type activityEntry struct {
	ID            int64           `json:"id"`
	Time          time.Time       `json:"time"`
	Actor         string          `json:"actor"`
	Client        *activityClient `json:"client"`
	Action        string          `json:"action"`
	Mailbox       *string         `json:"mailbox"`
	Filters       map[string]any  `json:"filters"`
	Outcome       string          `json:"outcome"`
	DurationMs    int64           `json:"durationMs"`
	SourceAddress string          `json:"sourceAddress"`
}

type activityClient struct {
	ClientID store.ClientID `json:"clientId"`
	Name     string         `json:"name"`
}

func newActivityEntry(entry store.ActivityEntry) activityEntry {
	res := activityEntry{
		ID:            entry.ID,
		Time:          entry.EndedAt,
		Actor:         entry.Actor,
		Action:        entry.Action,
		Filters:       entry.Filters,
		Outcome:       entry.Outcome,
		DurationMs:    entry.Duration.Milliseconds(),
		SourceAddress: entry.SourceAddress,
	}
	if entry.ClientID != "" {
		res.Client = &activityClient{ClientID: entry.ClientID, Name: entry.ClientName}
	}
	if entry.Mailbox != "" {
		res.Mailbox = &entry.Mailbox
	}
	return res
}

// listActivity lists the Activity log, newest first.
func (a *API) listActivity(w http.ResponseWriter, r *http.Request, _ session) error {
	filter, err := readActivityFilter(r)
	if err != nil {
		return err
	}
	recordActivityFilter(activityOf(r), filter)
	pageSize := filter.Limit
	filter.Limit++ // One more entry shows whether another page follows.
	stored, err := a.store.Activity(r.Context(), filter)
	if err != nil {
		return err
	}

	page := struct {
		Entries    []activityEntry `json:"entries"`
		NextCursor *string         `json:"nextCursor"`
	}{Entries: []activityEntry{}}
	if len(stored) > pageSize {
		stored = stored[:pageSize]
		page.NextCursor = new(strconv.FormatInt(stored[pageSize-1].ID, 10))
	}
	for _, entry := range stored {
		page.Entries = append(page.Entries, newActivityEntry(entry))
	}
	writeJSON(w, http.StatusOK, page)
	return nil
}

// recordActivityFilter adds what the list is narrowed down to, but not which page it is.
func recordActivityFilter(act *activity, filter store.ActivityFilter) {
	act.setFilter("client", filter.Client)
	act.setFilter("mailbox", filter.Mailbox)
	act.setFilter("action", filter.Action)
	act.setFilter("outcome", filter.Outcome)
	if !filter.From.IsZero() {
		act.setFilter("from", filter.From.UTC())
	}
	if !filter.To.IsZero() {
		act.setFilter("to", filter.To.UTC())
	}
}

func readActivityFilter(r *http.Request) (store.ActivityFilter, error) {
	none := store.ActivityFilter{}
	query, err := readQuery(r, "client", "mailbox", "action", "outcome", "from", "to", "limit", "cursor")
	if err != nil {
		return none, err
	}
	filter := store.ActivityFilter{
		Client:  query.Get("client"),
		Mailbox: query.Get("mailbox"),
		Action:  query.Get("action"),
		Outcome: query.Get("outcome"),
	}
	if filter.From, err = queryTime(query, "from"); err != nil {
		return none, err
	}
	if filter.To, err = queryTime(query, "to"); err != nil {
		return none, err
	}
	if filter.Limit, err = queryLimit(query, defaultActivityLimit, maxActivityLimit); err != nil {
		return none, err
	}
	if cursor := query.Get("cursor"); cursor != "" {
		filter.After, err = strconv.ParseInt(cursor, 10, 64)
		if err != nil || filter.After <= 0 {
			return none, errInvalidCursor
		}
	}
	return filter, nil
}
