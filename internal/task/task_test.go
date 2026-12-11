package task

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/airiclenz/capcom/store"

	"github.com/airiclenz/doolittle/internal/space"
)

func TestGet_Inbox_ReturnsStandingTask(t *testing.T) {
	t.Parallel()
	service, _ := newService(t)

	got, err := service.Get(context.Background(), testSpaceID, space.InboxID)

	if err != nil {
		t.Fatalf("Get(inbox) = %v", err)
	}
	if got.ID != space.InboxID || !got.IsStanding || got.ETag == "" {
		t.Errorf("Get(inbox) = %+v, want standing inbox with an etag", got)
	}
}

func TestGet_UnknownID_ErrNotFound(t *testing.T) {
	t.Parallel()
	service, _ := newService(t)

	_, err := service.Get(context.Background(), testSpaceID, "no-such-task")

	if !errors.Is(err, ErrNotFound) {
		t.Errorf("Get(no-such-task) = %v, want ErrNotFound", err)
	}
}

func TestGet_PrefixOfSeveralIDs_ErrNotFound(t *testing.T) {
	t.Parallel()
	service, data := newService(t)
	createIssue(t, data, store.NewIssue{ID: "inbox-two", Title: "Inbox two"})

	_, err := service.Get(context.Background(), testSpaceID, "inb")

	if !errors.Is(err, ErrNotFound) {
		t.Errorf("Get(inb) = %v, want ErrNotFound", err)
	}
}

func TestGet_Body_NotesWithoutLogAndBlankLines(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		body string
		want string
	}{
		{
			name: "blank lines around the notes",
			body: "\n\n  \nfirst\n\nsecond\n\n\n",
			want: "first\n\nsecond",
		},
		{
			name: "log section between notes",
			body: "intro\n\n## Log\n\n- 2026-12-11 user: entry\n\n## After\n\nmore\n",
			want: "intro\n\n## After\n\nmore",
		},
		{
			name: "log heading inside a fenced code block",
			body: "before\n\n```\n## Log\n```\n\nafter\n",
			want: "before\n\n```\n## Log\n```\n\nafter",
		},
		{
			name: "log heading after an unclosed fence",
			body: "before\n```\n## Log\n- entry\n",
			want: "before\n```",
		},
		{
			name: "deeper heading stays in the log section",
			body: "notes\n\n## Log\n\n### detail\n- entry\n",
			want: "notes",
		},
	}
	service, data := newService(t)
	for index, tt := range tests {
		id := fmt.Sprintf("body-%d", index)
		createIssue(t, data, store.NewIssue{ID: id, Title: tt.name, Body: tt.body})

		t.Run(tt.name, func(t *testing.T) {
			got, err := service.Get(context.Background(), testSpaceID, id)

			if err != nil {
				t.Fatalf("Get(%s) = %v", id, err)
			}
			if got.Notes != tt.want {
				t.Errorf("Notes = %q, want %q", got.Notes, tt.want)
			}
		})
	}
}

func TestGet_AppendedLog_NotesWithoutIt(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	service, data := newService(t)
	createIssue(t, data, store.NewIssue{ID: "buy-milk", Title: "Buy milk", Body: "Oat milk.\n"})
	_, err := data.AppendLog(ctx, "buy-milk", "asked the shop", store.LogOptions{Author: "user"})
	if err != nil {
		t.Fatalf("AppendLog() = %v", err)
	}

	got, err := service.Get(ctx, testSpaceID, "buy-milk")

	if err != nil {
		t.Fatalf("Get(buy-milk) = %v", err)
	}
	if got.Notes != "Oat milk." {
		t.Errorf("Notes = %q, want %q", got.Notes, "Oat milk.")
	}
}

func TestTree_FreshSpace_ShowsInbox(t *testing.T) {
	t.Parallel()
	service, _ := newService(t)

	nodes, err := service.Tree(context.Background(), testSpaceID, false)

	if err != nil {
		t.Fatalf("Tree() = %v", err)
	}
	if len(nodes) != 1 || nodes[0].ID != space.InboxID {
		t.Errorf("Tree() = %+v, want only inbox", nodes)
	}
}

func TestTree_ClosedTask_ShownOnlyWhenIncluded(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	service, data := newService(t)
	createIssue(t, data, store.NewIssue{ID: "buy-milk", Parent: space.InboxID, Title: "Buy milk"})
	if _, err := data.CloseIssue(ctx, "buy-milk", "Completed", store.CloseOptions{}); err != nil {
		t.Fatalf("CloseIssue() = %v", err)
	}

	open, errOpen := service.Tree(ctx, testSpaceID, false)
	all, errAll := service.Tree(ctx, testSpaceID, true)

	if errOpen != nil || errAll != nil {
		t.Fatalf("Tree() = %v, %v", errOpen, errAll)
	}
	if len(open) != 1 || len(open[0].Children) != 0 {
		t.Errorf("Tree(open) = %+v, want inbox without children", open)
	}
	if len(all) != 1 || len(all[0].Children) != 1 || all[0].Children[0].ID != "buy-milk" {
		t.Errorf("Tree(closed included) = %+v, want buy-milk under inbox", all)
	}
}

func TestReady_OpenTask_Listed(t *testing.T) {
	t.Parallel()
	service, data := newService(t)
	createIssue(t, data, store.NewIssue{ID: "buy-milk", Parent: space.InboxID, Title: "Buy milk"})

	got, err := service.Ready(context.Background(), testSpaceID)

	if err != nil {
		t.Fatalf("Ready() = %v", err)
	}
	if ids := summaryIDs(got); !slices.Equal(ids, []string{"buy-milk"}) {
		t.Errorf("Ready() ids = %v, want [buy-milk]", ids)
	}
}

func TestSearch_TitleWord_FindsTask(t *testing.T) {
	t.Parallel()
	service, data := newService(t)
	createIssue(t, data, store.NewIssue{ID: "buy-milk", Parent: space.InboxID, Title: "Buy milk"})

	got, err := service.Search(context.Background(), testSpaceID, "milk")

	if err != nil {
		t.Fatalf("Search() = %v", err)
	}
	if ids := summaryIDs(got); !slices.Equal(ids, []string{"buy-milk"}) {
		t.Errorf("Search(milk) ids = %v, want [buy-milk]", ids)
	}
}

func TestReads_UnknownSpace_ErrUnknownSpace(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	service, _ := newService(t)
	reads := map[string]func() error{
		"Get": func() error {
			_, err := service.Get(ctx, "nowhere", space.InboxID)
			return err
		},
		"Tree": func() error {
			_, err := service.Tree(ctx, "nowhere", false)
			return err
		},
		"Ready": func() error {
			_, err := service.Ready(ctx, "nowhere")
			return err
		},
		"Search": func() error {
			_, err := service.Search(ctx, "nowhere", "milk")
			return err
		},
	}
	for name, read := range reads {
		t.Run(name, func(t *testing.T) {
			err := read()

			if !errors.Is(err, ErrUnknownSpace) {
				t.Errorf("%s() = %v, want ErrUnknownSpace", name, err)
			}
		})
	}
}

func TestActor_Author(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		actor Actor
		want  string
	}{
		{name: "user", actor: Actor{Kind: ActorUser}, want: "user"},
		{name: "ai", actor: Actor{Kind: ActorAI}, want: "ai"},
		{name: "scheduler", actor: Actor{Kind: ActorScheduler}, want: "scheduler"},
		{name: "mcp", actor: Actor{Kind: ActorMCP}, want: "mcp"},
		{name: "named mcp", actor: Actor{Kind: ActorMCP, Name: "laptop"}, want: "mcp (laptop)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := tt.actor.Author()

			if got != tt.want {
				t.Errorf("Author() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestActor_Validate(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		actor     Actor
		isInvalid bool
	}{
		{name: "user without a name", actor: Actor{Kind: ActorUser}},
		{name: "mcp with a name", actor: Actor{Kind: ActorMCP, Name: "laptop"}},
		{name: "unknown kind", actor: Actor{Kind: "robot"}, isInvalid: true},
		{name: "empty kind", actor: Actor{}, isInvalid: true},
		{name: "colon in name", actor: Actor{Kind: ActorAI, Name: "a:b"}, isInvalid: true},
		{name: "newline in name", actor: Actor{Kind: ActorAI, Name: "a\nb"}, isInvalid: true},
		{name: "carriage return in name", actor: Actor{Kind: ActorAI, Name: "a\rb"}, isInvalid: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := tt.actor.Validate()

			if tt.isInvalid != errors.Is(err, ErrInvalid) || (!tt.isInvalid && err != nil) {
				t.Errorf("Validate() = %v, want invalid %v", err, tt.isInvalid)
			}
		})
	}
}

func TestMapStoreError_StoreErrors_MapOntoSentinels(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		err  error
		want error
	}{
		{name: "not found", err: fmt.Errorf("x: %w", store.ErrNotFound), want: ErrNotFound},
		{
			name: "ambiguous",
			err:  &store.AmbiguousError{Name: "inb", Candidates: []string{"inbox", "inbox-two"}},
			want: ErrNotFound,
		},
		{
			name: "refused not found dependency",
			err:  &store.RefusalError{Reason: store.RefusalNotFound, Message: "no dep x"},
			want: ErrNotFound,
		},
		{name: "invalid id", err: fmt.Errorf("x: %w", store.ErrInvalidID), want: ErrInvalid},
		{name: "invalid value", err: fmt.Errorf("x: %w", store.ErrInvalidValue), want: ErrInvalid},
		{name: "refused", err: fmt.Errorf("x: %w", store.ErrRefused), want: ErrRefused},
		{
			name: "dependency cycle",
			err:  &store.RefusalError{Reason: store.RefusalCycle, Message: "cycle a, b, a"},
			want: ErrRefused,
		},
		{
			name: "dependents",
			err:  &store.DependentsError{Path: "a.md", ID: "a", Message: "b depends on a"},
			want: ErrRefused,
		},
		{name: "exists", err: fmt.Errorf("x: %w", store.ErrExists), want: ErrRefused},
		{
			name: "format",
			err:  &store.FormatError{Path: "a.md", Key: "ext", Needed: 8, Declared: 7},
			want: ErrRefused,
		},
		{name: "format too new", err: fmt.Errorf("x: %w", store.ErrFormatTooNew), want: ErrRefused},
		{name: "closed", err: store.ErrClosed, want: ErrRefused},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := mapStoreError(tt.err)

			if !errors.Is(got, tt.want) {
				t.Errorf("mapStoreError(%v) = %v, want %v", tt.err, got, tt.want)
			}
			if got.Error() != tt.err.Error() {
				t.Errorf("message = %q, want capcom's %q", got.Error(), tt.err.Error())
			}
		})
	}
}

func TestMapStoreError_OtherErrors_Unchanged(t *testing.T) {
	t.Parallel()

	got := mapStoreError(context.Canceled)
	gotNil := mapStoreError(nil)

	if got != context.Canceled || gotNil != nil {
		t.Errorf("mapStoreError() = %v, %v, want context.Canceled, nil", got, gotNil)
	}
}

// summaryIDs returns the ids of summaries, in order.
func summaryIDs(summaries []Summary) []string {
	ids := make([]string, 0, len(summaries))
	for _, summary := range summaries {
		ids = append(ids, summary.ID)
	}
	return ids
}
