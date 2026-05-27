package sqlite

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"serverlite/internal/auth"
)

func TestHostStoreCRUD(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := openTestStore(t, ctx, filepath.Join(t.TempDir(), "hosts.sqlite3"))

	host, err := store.CreateHost(ctx, auth.CreateHostInput{Name: "Prod", Host: "10.0.0.1", Port: 22, Username: "root"})
	if err != nil {
		t.Fatalf("CreateHost() error = %v", err)
	}

	// 重复 host+port+user 触发唯一约束。
	if _, err := store.CreateHost(ctx, auth.CreateHostInput{Name: "Prod2", Host: "10.0.0.1", Port: 22, Username: "root"}); !errors.Is(err, auth.ErrHostAlreadyExists) {
		t.Fatalf("expected ErrHostAlreadyExists, got %v", err)
	}

	remark := "moved"
	updated, err := store.UpdateHost(ctx, host.ID, auth.UpdateHostInput{Remark: &remark})
	if err != nil || updated.Remark != "moved" {
		t.Fatalf("UpdateHost() = %+v, err = %v", updated, err)
	}

	list, err := store.ListHosts(ctx)
	if err != nil || len(list) != 1 {
		t.Fatalf("ListHosts() = %+v, err = %v", list, err)
	}

	if err := store.DeleteHost(ctx, host.ID); err != nil {
		t.Fatalf("DeleteHost() error = %v", err)
	}
	if _, err := store.GetHost(ctx, host.ID); !errors.Is(err, auth.ErrHostNotFound) {
		t.Fatalf("after delete GetHost = %v, want ErrHostNotFound", err)
	}
}

func TestHostStoreRejectsInvalidInput(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := openTestStore(t, ctx, filepath.Join(t.TempDir(), "hosts.sqlite3"))

	cases := []auth.CreateHostInput{
		{Name: "", Host: "1.2.3.4", Port: 22, Username: "root"},
		{Name: "x", Host: "", Port: 22, Username: "root"},
		{Name: "x", Host: "1.2.3.4", Port: 0, Username: "root"},
		{Name: "x", Host: "1.2.3.4", Port: 22, Username: ""},
		{Name: "x", Host: "bad host\n", Port: 22, Username: "root"},
	}
	for i, in := range cases {
		if _, err := store.CreateHost(ctx, in); !errors.Is(err, auth.ErrInvalidHostInput) {
			t.Fatalf("case %d expected ErrInvalidHostInput, got %v", i, err)
		}
	}
}

func TestKnownHostKeyRoundTrip(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := openTestStore(t, ctx, filepath.Join(t.TempDir(), "hostkey.sqlite3"))

	if _, err := store.GetHostKey(ctx, "10.0.0.1", 22); !errors.Is(err, auth.ErrHostKeyNotFound) {
		t.Fatalf("expected ErrHostKeyNotFound, got %v", err)
	}
	entry := auth.KnownHostKey{Host: "10.0.0.1", Port: 22, KeyType: "ssh-ed25519", Fingerprint: "SHA256:abc"}
	if err := store.TrustHostKey(ctx, entry); err != nil {
		t.Fatalf("TrustHostKey() error = %v", err)
	}
	got, err := store.GetHostKey(ctx, "10.0.0.1", 22)
	if err != nil || got.Fingerprint != "SHA256:abc" {
		t.Fatalf("GetHostKey() = %+v, err = %v", got, err)
	}
	if err := store.DeleteHostKey(ctx, "10.0.0.1", 22); err != nil {
		t.Fatalf("DeleteHostKey() error = %v", err)
	}
	if _, err := store.GetHostKey(ctx, "10.0.0.1", 22); !errors.Is(err, auth.ErrHostKeyNotFound) {
		t.Fatalf("after delete = %v, want ErrHostKeyNotFound", err)
	}
}
