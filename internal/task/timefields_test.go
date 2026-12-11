package task

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/airiclenz/capcom/store"

	"github.com/airiclenz/doolittle/internal/space"
	"github.com/airiclenz/doolittle/internal/timefield"
)

// newServiceAt opens a fresh space under t.TempDir() as newService does and
// also returns the root of its data repository, for tests that read or write
// the store's files.
func newServiceAt(t *testing.T) (*Service, *store.Store, string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}

	root := t.TempDir()
	set, err := space.OpenAll(context.Background(), []space.Config{{ID: testSpaceID, Path: root}})
	if err != nil {
		t.Fatalf("OpenAll() = %v", err)
	}
	t.Cleanup(func() {
		if err := set.Close(); err != nil {
			t.Errorf("Close() = %v", err)
		}
	})

	opened, err := set.Get(testSpaceID)
	if err != nil {
		t.Fatalf("Get(%s) = %v", testSpaceID, err)
	}
	return New(set), opened.Store, root
}

// moment parses text as a time field Moment and fails the test when it does
// not parse.
func moment(t *testing.T, text string) *timefield.Moment {
	t.Helper()
	parsed, err := timefield.ParseMoment(text)
	if err != nil {
		t.Fatalf("ParseMoment(%q) = %v", text, err)
	}
	return &parsed
}

// rule parses text as a time field Rule and fails the test when it does not
// parse.
func rule(t *testing.T, text string) *timefield.Rule {
	t.Helper()
	parsed, err := timefield.ParseRule(text)
	if err != nil {
		t.Fatalf("ParseRule(%q) = %v", text, err)
	}
	return &parsed
}

// issueFile returns the content of the file of the Issue id under root and
// fails the test when there is not exactly one.
func issueFile(t *testing.T, root string, id string) string {
	t.Helper()
	var paths []string
	walk := func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() && entry.Name() == id+".md" {
			paths = append(paths, path)
		}
		return nil
	}
	if err := filepath.WalkDir(filepath.Join(root, ".capcom", "issues"), walk); err != nil {
		t.Fatalf("WalkDir() = %v", err)
	}
	if len(paths) != 1 {
		t.Fatalf("files of Issue %s = %v, want one", id, paths)
	}
	content, err := os.ReadFile(paths[0])
	if err != nil {
		t.Fatalf("ReadFile() = %v", err)
	}
	return string(content)
}

// extOf returns the ext map of the Issue id as the store holds it.
func extOf(t *testing.T, data *store.Store, id string) map[string]string {
	t.Helper()
	issue, err := data.Issue(context.Background(), id)
	if err != nil {
		t.Fatalf("Issue(%s) = %v", id, err)
	}
	return issue.Ext
}

// sameMoment reports whether got and want hold the same Moment text, nil
// holding none.
func sameMoment(got *timefield.Moment, want *timefield.Moment) bool {
	return extText(got) == extText(want)
}

// sameRule reports whether got and want hold the same Rule text, nil holding
// none.
func sameRule(got *timefield.Rule, want *timefield.Rule) bool {
	return extText(got) == extText(want)
}

func TestCreate_TimeFields_WrittenToExtAndReadBack(t *testing.T) {
	t.Parallel()
	service, _, root := newServiceAt(t)
	ctx := context.Background()
	due := moment(t, "2026-12-24")
	start := moment(t, "2026-12-20T09:30:00+01:00")
	recur := rule(t, "FREQ=YEARLY;BYMONTH=12")

	created, err := service.Create(ctx, testSpaceID, testActor, NewTask{
		Title: "Wrap the presents",
		Due:   due,
		Start: start,
		Recur: recur,
	})
	if err != nil {
		t.Fatalf("Create() = %v", err)
	}

	got, err := service.Get(ctx, testSpaceID, created.ID)
	if err != nil {
		t.Fatalf("Get() = %v", err)
	}
	for _, task := range []Task{created, got} {
		isEveryFieldRead := sameMoment(task.Due, due) && sameMoment(task.Start, start) &&
			sameRule(task.Recur, recur) && task.InvalidExt == nil
		if !isEveryFieldRead {
			t.Errorf("task = %+v, want due, start and recur as created", task)
		}
	}
	file := issueFile(t, root, created.ID)
	for _, line := range []string{
		"\next:\n",
		"\n  due: 2026-12-24\n",
		"\n  start: 2026-12-20T09:30:00+01:00\n",
		"\n  recur: FREQ=YEARLY;BYMONTH=12\n",
	} {
		if !strings.Contains(file, line) {
			t.Errorf("Issue file = %q, want a line holding %q", file, line)
		}
	}
}

func TestCreate_NoTimeFields_NoExt(t *testing.T) {
	t.Parallel()
	service, data, root := newServiceAt(t)
	created := createTask(t, service, NewTask{Title: "Water the plants", Due: &timefield.Moment{}})

	if ext := extOf(t, data, created.ID); ext != nil {
		t.Errorf("ext = %v, want none", ext)
	}
	if file := issueFile(t, root, created.ID); strings.Contains(file, "ext:") {
		t.Errorf("Issue file = %q, want no ext key", file)
	}
}

func TestUpdate_TimeFields_SetChangeUnset(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		key    string
		values []string
		edit   func(t *testing.T, current Task, text string) Edit
		text   func(task Task) string
	}{
		{
			name:   "due",
			key:    extDue,
			values: []string{"2026-12-24", "2026-12-31T18:00:00Z", ""},
			edit: func(t *testing.T, current Task, text string) Edit {
				return Edit{Due: &Change[*timefield.Moment]{Seen: current.Due, New: optionalMoment(t, text)}}
			},
			text: func(task Task) string { return extText(task.Due) },
		},
		{
			name:   "start",
			key:    extStart,
			values: []string{"2026-12-01", "2026-12-02", ""},
			edit: func(t *testing.T, current Task, text string) Edit {
				return Edit{Start: &Change[*timefield.Moment]{Seen: current.Start, New: optionalMoment(t, text)}}
			},
			text: func(task Task) string { return extText(task.Start) },
		},
		{
			name:   "recur",
			key:    extRecur,
			values: []string{"FREQ=WEEKLY;BYDAY=MO", "FREQ=DAILY;COUNT=3", ""},
			edit: func(t *testing.T, current Task, text string) Edit {
				var recur *timefield.Rule
				if text != "" {
					recur = rule(t, text)
				}
				return Edit{Recur: &Change[*timefield.Rule]{Seen: current.Recur, New: recur}}
			},
			text: func(task Task) string { return extText(task.Recur) },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			service, data, _ := newServiceAt(t)
			current := createTask(t, service, NewTask{Title: "Call grandma"})
			ctx := context.Background()

			for _, text := range tt.values {
				updated, err := service.Update(ctx, testSpaceID, testActor, current.ID, tt.edit(t, current, text))
				if err != nil {
					t.Fatalf("Update(%q) = %v", text, err)
				}
				if got := tt.text(updated); got != text {
					t.Errorf("Update(%q) %s = %q, want %q", text, tt.name, got, text)
				}
				stored, isSet := extOf(t, data, current.ID)[tt.key]
				if stored != text || isSet != (text != "") {
					t.Errorf("Update(%q) ext[%s] = %q, set %t", text, tt.key, stored, isSet)
				}
				current = updated
			}
		})
	}
}

// optionalMoment parses text as a Moment, or returns nil for "".
func optionalMoment(t *testing.T, text string) *timefield.Moment {
	t.Helper()
	if text == "" {
		return nil
	}
	return moment(t, text)
}

func TestUpdate_StaleDue_ConflictsWhileTitleEditLands(t *testing.T) {
	t.Parallel()
	service, _, _ := newServiceAt(t)
	ctx := context.Background()
	read := createTask(t, service, NewTask{Title: "Book the train", Due: moment(t, "2026-12-20")})

	_, err := service.Update(ctx, testSpaceID, testActor, read.ID, Edit{
		Due: &Change[*timefield.Moment]{Seen: read.Due, New: moment(t, "2026-12-21")},
	})
	if err != nil {
		t.Fatalf("Update(due) = %v", err)
	}
	if _, err := service.Update(ctx, testSpaceID, testActor, read.ID, Edit{
		Title: &Change[string]{Seen: read.Title, New: "Book the night train"},
	}); err != nil {
		t.Fatalf("Update(title) with the due changed since = %v", err)
	}

	_, err = service.Update(ctx, testSpaceID, testActor, read.ID, Edit{
		Due: &Change[*timefield.Moment]{Seen: read.Due, New: moment(t, "2026-12-22")},
	})

	var conflict *ConflictError
	if !errors.As(err, &conflict) || !errors.Is(err, ErrConflict) {
		t.Fatalf("Update(stale due) = %v, want a *ConflictError matching ErrConflict", err)
	}
	isCurrentShown := slices.Equal(conflict.Fields, []string{FieldDue}) &&
		extText(conflict.Current.Due) == "2026-12-21" &&
		conflict.Current.Title == "Book the night train"
	if !isCurrentShown {
		t.Errorf("ConflictError = %+v, want due changed and the current task", conflict)
	}
}

func TestUpdate_SeenEqualMomentInOtherOffset_NoConflict(t *testing.T) {
	t.Parallel()
	service, _, _ := newServiceAt(t)
	ctx := context.Background()
	current := createTask(t, service, NewTask{
		Title: "Join the call",
		Due:   moment(t, "2026-12-24T10:00:00+05:30"),
	})

	updated, err := service.Update(ctx, testSpaceID, testActor, current.ID, Edit{
		Due: &Change[*timefield.Moment]{
			Seen: moment(t, "2026-12-24T04:30:00Z"),
			New:  moment(t, "2026-12-24T11:00:00+05:30"),
		},
	})
	if err != nil {
		t.Fatalf("Update() = %v", err)
	}
	if got := extText(updated.Due); got != "2026-12-24T11:00:00+05:30" {
		t.Errorf("Update() due = %q, want the new value", got)
	}

	unchanged, err := service.Update(ctx, testSpaceID, testActor, current.ID, Edit{
		Due: &Change[*timefield.Moment]{
			Seen: moment(t, "2026-12-24T11:00:00+05:30"),
			New:  moment(t, "2026-12-24T05:30:00Z"),
		},
	})
	if err != nil {
		t.Fatalf("Update(equal New) = %v", err)
	}
	if unchanged.ETag != updated.ETag {
		t.Errorf("Update(equal New) etag = %q, want %q unwritten", unchanged.ETag, updated.ETag)
	}
}

func TestUpdate_InvalidStoredValue_ListedAndCleared(t *testing.T) {
	t.Parallel()
	service, data, _ := newServiceAt(t)
	ctx := context.Background()
	created := createTask(t, service, NewTask{Title: "Renew the passport", Start: moment(t, "2026-12-01")})
	if _, err := data.Update(ctx, created.ID, store.IssueUpdate{
		SetExt: map[string]string{extDue: "next friday", extRecur: "RRULE:FREQ=DAILY"},
	}); err != nil {
		t.Fatalf("store Update() = %v", err)
	}

	current, err := service.Get(ctx, testSpaceID, created.ID)
	if err != nil {
		t.Fatalf("Get() = %v", err)
	}
	if current.Due != nil || current.Recur != nil || extText(current.Start) != "2026-12-01" ||
		!slices.Equal(current.InvalidExt, []string{extDue, extRecur}) {
		t.Fatalf("Get() = %+v, want due and recur invalid, start kept", current)
	}

	cleared, err := service.Update(ctx, testSpaceID, testActor, current.ID, Edit{
		Due: &Change[*timefield.Moment]{Seen: current.Due, New: nil},
	})
	if err != nil {
		t.Fatalf("Update() = %v", err)
	}
	if !slices.Equal(cleared.InvalidExt, []string{extRecur}) {
		t.Errorf("Update() InvalidExt = %v, want only recur left", cleared.InvalidExt)
	}
	if _, isSet := extOf(t, data, current.ID)[extDue]; isSet {
		t.Errorf("ext holds %s after clearing it", extDue)
	}
}

// formatLine matches the format key line of a store's config.yaml.
var formatLine = regexp.MustCompile(`(?m)^format: *\d+$`)

func TestCreate_TimeFieldOnStoreBelowExtFormat_ErrRefused(t *testing.T) {
	t.Parallel()
	service, _, root := newServiceAt(t)
	configPath := filepath.Join(root, ".capcom", "config.yaml")
	config, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("ReadFile() = %v", err)
	}
	if !formatLine.Match(config) {
		t.Fatalf("config.yaml = %q, want a format line", config)
	}
	lowered := formatLine.ReplaceAll(config, []byte("format: 7"))
	if err := os.WriteFile(configPath, lowered, 0o644); err != nil {
		t.Fatalf("WriteFile() = %v", err)
	}

	_, err = service.Create(context.Background(), testSpaceID, testActor, NewTask{
		Title: "Plan the trip",
		Due:   moment(t, "2027-01-15"),
	})

	var format *store.FormatError
	if !errors.Is(err, ErrRefused) || !errors.As(err, &format) {
		t.Errorf("Create() = %v, want ErrRefused keeping the *store.FormatError", err)
	}
}
