package audit

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"
)

type fakeStore struct {
	appended   []Event
	listInput  ListInput
	listResult ListResult
	listErr    error
	appendErr  error
}

func (f *fakeStore) Append(_ context.Context, event Event) error {
	if f.appendErr != nil {
		return f.appendErr
	}
	f.appended = append(f.appended, event)
	return nil
}

func (f *fakeStore) List(_ context.Context, input ListInput) (ListResult, error) {
	f.listInput = input
	return f.listResult, f.listErr
}

func newTestService(t *testing.T, store *fakeStore, fixedNow time.Time) *Service {
	t.Helper()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return NewService(ServiceConfig{
		Store:  store,
		Now:    func() time.Time { return fixedNow },
		Logger: logger,
	})
}

func TestServiceAppendValidatesAction(t *testing.T) {
	t.Parallel()
	service := newTestService(t, &fakeStore{}, time.Unix(0, 0))
	_, err := service.Append(context.Background(), AppendInput{
		Action: "bogus.action",
		Result: ResultSuccess,
	})
	if !errors.Is(err, ErrInvalidAction) {
		t.Fatalf("Append() error = %v, want ErrInvalidAction", err)
	}
}

func TestServiceAppendValidatesResult(t *testing.T) {
	t.Parallel()
	service := newTestService(t, &fakeStore{}, time.Unix(0, 0))
	_, err := service.Append(context.Background(), AppendInput{
		Action: ActionAuthLogin,
		Result: "bogus",
	})
	if !errors.Is(err, ErrInvalidResult) {
		t.Fatalf("Append() error = %v, want ErrInvalidResult", err)
	}
}

func TestServiceAppendPopulatesEvent(t *testing.T) {
	t.Parallel()
	store := &fakeStore{}
	fixed := time.Date(2026, 5, 26, 12, 0, 0, 0, time.UTC)
	service := newTestService(t, store, fixed)

	event, err := service.Append(context.Background(), AppendInput{
		ActorID:       "  user-1  ",
		ActorUsername: " admin ",
		Action:        ActionHostUpdate,
		TargetType:    " user ",
		TargetID:      " user-2 ",
		Result:        ResultSuccess,
		Metadata:      map[string]any{"role": "operator"},
		RemoteAddr:    " 192.0.2.5:1234 ",
		UserAgent:     " curl/8 ",
	})
	if err != nil {
		t.Fatalf("Append() error = %v", err)
	}

	if event.ID == "" {
		t.Fatal("Append() returned empty ID")
	}
	if !event.OccurredAt.Equal(fixed) {
		t.Fatalf("OccurredAt = %v, want %v", event.OccurredAt, fixed)
	}
	if event.ActorID != "user-1" || event.ActorUsername != "admin" {
		t.Fatalf("actor not trimmed: %+v", event)
	}
	if event.TargetType != "user" || event.TargetID != "user-2" {
		t.Fatalf("target not trimmed: %+v", event)
	}
	if event.RemoteAddr != "192.0.2.5:1234" || event.UserAgent != "curl/8" {
		t.Fatalf("request fields not trimmed: %+v", event)
	}
	if len(store.appended) != 1 || store.appended[0].ID != event.ID {
		t.Fatalf("store appended = %+v, want one matching event", store.appended)
	}
}

func TestServiceAppendPropagatesStoreError(t *testing.T) {
	t.Parallel()
	boom := errors.New("boom")
	service := newTestService(t, &fakeStore{appendErr: boom}, time.Unix(0, 0))

	_, err := service.Append(context.Background(), AppendInput{
		Action: ActionAuthLogin,
		Result: ResultSuccess,
	})
	if !errors.Is(err, boom) {
		t.Fatalf("Append() error = %v, want wraps boom", err)
	}
}

func TestServiceListClampsLimit(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		input    int
		expected int
	}{
		{"zero defaults", 0, defaultListLimit},
		{"negative defaults", -10, defaultListLimit},
		{"in range", 25, 25},
		{"oversize clamps", maxListLimit + 100, maxListLimit},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			store := &fakeStore{}
			service := newTestService(t, store, time.Unix(0, 0))
			_, err := service.List(context.Background(), ListInput{Limit: tc.input})
			if err != nil {
				t.Fatalf("List() error = %v", err)
			}
			if store.listInput.Limit != tc.expected {
				t.Fatalf("Limit = %d, want %d", store.listInput.Limit, tc.expected)
			}
		})
	}
}

func TestServiceListRejectsInvalidAction(t *testing.T) {
	t.Parallel()
	service := newTestService(t, &fakeStore{}, time.Unix(0, 0))
	_, err := service.List(context.Background(), ListInput{Action: "bogus.action"})
	if !errors.Is(err, ErrInvalidAction) {
		t.Fatalf("List() error = %v, want ErrInvalidAction", err)
	}
}

func TestServiceListPassesThroughResult(t *testing.T) {
	t.Parallel()
	expected := ListResult{
		Events:     []Event{{ID: "evt_1", Action: ActionAuthLogin, Result: ResultSuccess}},
		NextCursor: "next",
		HasMore:    true,
	}
	store := &fakeStore{listResult: expected}
	service := newTestService(t, store, time.Unix(0, 0))

	got, err := service.List(context.Background(), ListInput{Limit: 10, ActorID: "user-1", Action: ActionAuthLogin})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if got.NextCursor != expected.NextCursor || got.HasMore != expected.HasMore || len(got.Events) != 1 {
		t.Fatalf("List() = %+v, want %+v", got, expected)
	}
	if store.listInput.ActorID != "user-1" || store.listInput.Action != ActionAuthLogin {
		t.Fatalf("filters not forwarded: %+v", store.listInput)
	}
}
