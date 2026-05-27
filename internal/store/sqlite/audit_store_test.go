package sqlite

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"serverlite/internal/audit"
)

func openTestAuditStore(t *testing.T, ctx context.Context) *AuditStore {
	t.Helper()
	authStore := openTestStore(t, ctx, filepath.Join(t.TempDir(), "serverlite.sqlite3"))
	t.Cleanup(func() { _ = authStore.Close() })
	return authStore.Audit()
}

func appendTestEvent(t *testing.T, ctx context.Context, store *AuditStore, event audit.Event) audit.Event {
	t.Helper()
	if err := store.Append(ctx, event); err != nil {
		t.Fatalf("Append() error = %v", err)
	}
	return event
}

func TestAuditStoreAppendAndList(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := openTestAuditStore(t, ctx)

	base := time.Date(2026, 5, 26, 12, 0, 0, 0, time.UTC)
	first := appendTestEvent(t, ctx, store, audit.Event{
		ID:            "evt_1",
		OccurredAt:    base,
		ActorID:       "user-1",
		ActorUsername: "admin",
		Action:        audit.ActionAuthLogin,
		Result:        audit.ResultSuccess,
		Metadata:      map[string]any{"ip": "192.0.2.10"},
		RemoteAddr:    "192.0.2.10:443",
		UserAgent:     "curl/8",
	})
	second := appendTestEvent(t, ctx, store, audit.Event{
		ID:         "evt_2",
		OccurredAt: base.Add(time.Second),
		ActorID:    "user-1",
		Action:     audit.ActionHostCreate,
		Result:     audit.ResultSuccess,
		TargetType: "user",
		TargetID:   "user-2",
	})

	result, err := store.List(ctx, audit.ListInput{Limit: 10})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(result.Events) != 2 {
		t.Fatalf("len(Events) = %d, want 2", len(result.Events))
	}
	if result.Events[0].ID != second.ID || result.Events[1].ID != first.ID {
		t.Fatalf("Events not in DESC order: %+v", result.Events)
	}
	if result.HasMore {
		t.Fatal("HasMore = true, want false")
	}
	if got := result.Events[1].Metadata["ip"]; got != "192.0.2.10" {
		t.Fatalf("metadata roundtrip failed: %v", result.Events[1].Metadata)
	}
}

func TestAuditStoreListFiltersAndCursor(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := openTestAuditStore(t, ctx)
	base := time.Date(2026, 5, 26, 12, 0, 0, 0, time.UTC)

	for i, action := range []audit.Action{
		audit.ActionAuthLogin,
		audit.ActionHostCreate,
		audit.ActionAuthLogin,
		audit.ActionHostUpdate,
	} {
		appendTestEvent(t, ctx, store, audit.Event{
			ID:         fmtEventID(i),
			OccurredAt: base.Add(time.Duration(i) * time.Second),
			ActorID:    "user-1",
			Action:     action,
			Result:     audit.ResultSuccess,
		})
	}

	// 按 action 过滤。
	filtered, err := store.List(ctx, audit.ListInput{Limit: 10, Action: audit.ActionAuthLogin})
	if err != nil {
		t.Fatalf("List(action) error = %v", err)
	}
	if len(filtered.Events) != 2 {
		t.Fatalf("filtered len = %d, want 2", len(filtered.Events))
	}
	for _, event := range filtered.Events {
		if event.Action != audit.ActionAuthLogin {
			t.Fatalf("filtered event has Action = %q", event.Action)
		}
	}

	// 游标分页：limit=2 → has_more=true，下一页接上。
	page1, err := store.List(ctx, audit.ListInput{Limit: 2})
	if err != nil {
		t.Fatalf("List(page1) error = %v", err)
	}
	if len(page1.Events) != 2 || !page1.HasMore || page1.NextCursor == "" {
		t.Fatalf("page1 = %+v, want 2 events + has_more", page1)
	}
	page2, err := store.List(ctx, audit.ListInput{Limit: 2, Cursor: page1.NextCursor})
	if err != nil {
		t.Fatalf("List(page2) error = %v", err)
	}
	if len(page2.Events) != 2 || page2.HasMore {
		t.Fatalf("page2 = %+v, want last 2 events", page2)
	}
	// 全集应当无重叠且按时间 DESC。
	seen := map[string]bool{}
	for _, event := range append(page1.Events, page2.Events...) {
		if seen[event.ID] {
			t.Fatalf("event %q returned twice across pages", event.ID)
		}
		seen[event.ID] = true
	}
}

func TestAuditStoreListTimeRange(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := openTestAuditStore(t, ctx)
	base := time.Date(2026, 5, 26, 12, 0, 0, 0, time.UTC)
	for i := 0; i < 5; i++ {
		appendTestEvent(t, ctx, store, audit.Event{
			ID:         fmtEventID(i),
			OccurredAt: base.Add(time.Duration(i) * time.Minute),
			Action:     audit.ActionAuthLogin,
			Result:     audit.ResultSuccess,
		})
	}

	result, err := store.List(ctx, audit.ListInput{
		Limit: 10,
		From:  base.Add(1 * time.Minute),
		To:    base.Add(4 * time.Minute),
	})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(result.Events) != 3 {
		t.Fatalf("len = %d, want 3 (events at +1, +2, +3)", len(result.Events))
	}
}

func fmtEventID(i int) string {
	return "evt_test_" + string(rune('a'+i))
}
