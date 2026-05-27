package systemd

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestParseListUnitsJSON(t *testing.T) {
	t.Parallel()
	raw := []byte(`[
	  {"unit":"nginx.service","load":"loaded","active":"active","sub":"running","description":"A high performance web server"},
	  {"unit":"failing.service","load":"loaded","active":"failed","sub":"failed","description":"Broken unit"}
	]`)
	units, err := parseListUnitsJSON(raw)
	if err != nil {
		t.Fatalf("parseListUnitsJSON() error = %v", err)
	}
	if len(units) != 2 {
		t.Fatalf("len = %d, want 2", len(units))
	}
	if units[0].Name != "nginx.service" || units[0].ActiveState != "active" || units[0].SubState != "running" {
		t.Fatalf("units[0] = %+v", units[0])
	}
	if units[1].ActiveState != "failed" {
		t.Fatalf("units[1].ActiveState = %q, want failed", units[1].ActiveState)
	}
}

func TestParseListUnitsJSONEmpty(t *testing.T) {
	t.Parallel()
	units, err := parseListUnitsJSON([]byte(""))
	if err != nil || units != nil {
		t.Fatalf("got (%v, %v), want (nil, nil)", units, err)
	}
}

func TestParseShowOutput(t *testing.T) {
	t.Parallel()
	raw := []byte(strings.Join([]string{
		"Id=nginx.service",
		"Description=A high performance web server",
		"LoadState=loaded",
		"ActiveState=active",
		"SubState=running",
		"UnitFileState=enabled",
		"FragmentPath=/lib/systemd/system/nginx.service",
		"MainPID=1234",
		"ActiveEnterTimestamp=Mon 2026-05-26 08:30:12 UTC",
		"Documentation=man:nginx(8) https://nginx.org/docs",
		"TriggeredBy=nginx.socket",
		"NotARecognizedKey=whatever",
	}, "\n"))
	detail, err := parseShowOutput(raw)
	if err != nil {
		t.Fatalf("parseShowOutput() error = %v", err)
	}
	if detail.Name != "nginx.service" || detail.Description != "A high performance web server" {
		t.Fatalf("detail = %+v", detail)
	}
	if detail.UnitFileState != "enabled" || detail.FragmentPath != "/lib/systemd/system/nginx.service" {
		t.Fatalf("detail = %+v", detail)
	}
	if detail.MainPID != 1234 {
		t.Fatalf("MainPID = %d, want 1234", detail.MainPID)
	}
	want := time.Date(2026, 5, 26, 8, 30, 12, 0, time.UTC)
	if !detail.StartedAt.Equal(want) {
		t.Fatalf("StartedAt = %v, want %v", detail.StartedAt, want)
	}
	if len(detail.DocURLs) != 2 || detail.DocURLs[1] != "https://nginx.org/docs" {
		t.Fatalf("DocURLs = %+v", detail.DocURLs)
	}
	if len(detail.Triggers) != 1 || detail.Triggers[0] != "nginx.socket" {
		t.Fatalf("Triggers = %+v", detail.Triggers)
	}
	if detail.Properties["NotARecognizedKey"] != "whatever" {
		t.Fatalf("unknown property dropped: %+v", detail.Properties)
	}
}

func TestValidateUnitName(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		input   string
		wantErr bool
	}{
		{"plain service", "nginx.service", false},
		{"timer", "backup.timer", false},
		{"templated", "getty@tty1.service", false},
		{"hyphen and underscore", "my_app-worker.service", false},
		{"empty", "", true},
		{"whitespace", "ngi nx.service", true},
		{"path traversal", "../etc/passwd", true},
		{"semicolon injection", "nginx.service;reboot", true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := validateUnitName(tc.input)
			if (err != nil) != tc.wantErr {
				t.Fatalf("validateUnitName(%q) error = %v, wantErr = %v", tc.input, err, tc.wantErr)
			}
		})
	}
}

func TestNormalizeServiceName(t *testing.T) {
	t.Parallel()
	tests := []struct {
		input   string
		want    string
		wantErr bool
	}{
		{"nginx", "nginx.service", false},
		{"nginx.service", "nginx.service", false},
		{"nginx.timer", "nginx.timer", false},
		{"  nginx  ", "nginx.service", false},
		{"", "", true},
		{"bad;name", "", true},
	}
	for _, tc := range tests {
		t.Run(tc.input, func(t *testing.T) {
			t.Parallel()
			got, err := normalizeServiceName(tc.input)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr = %v", err, tc.wantErr)
			}
			if !tc.wantErr && got != tc.want {
				t.Fatalf("got = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestServiceShowUnitNotFound(t *testing.T) {
	t.Parallel()
	service := NewService(NewFixtureLister())
	_, err := service.ShowUnit(context.Background(), "nonexistent.service")
	if !errors.Is(err, ErrUnitNotFound) {
		t.Fatalf("ShowUnit() error = %v, want ErrUnitNotFound", err)
	}
}

func TestServiceListUnitsFilter(t *testing.T) {
	t.Parallel()
	service := NewService(NewFixtureLister())
	tests := []struct {
		filter StateFilter
		want   int
	}{
		{StateFilterAll, 5},
		{StateFilterRunning, 3},
		{StateFilterFailed, 1},
		{StateFilterInactive, 1},
	}
	for _, tc := range tests {
		t.Run(string(tc.filter), func(t *testing.T) {
			t.Parallel()
			units, err := service.ListUnits(context.Background(), tc.filter)
			if err != nil {
				t.Fatalf("ListUnits() error = %v", err)
			}
			if len(units) != tc.want {
				t.Fatalf("len = %d, want %d", len(units), tc.want)
			}
		})
	}
}

func TestSystemctlListerWithFakeRunner(t *testing.T) {
	t.Parallel()
	lister := &SystemctlLister{
		binary: "systemctl",
		runner: func(_ context.Context, _ string, args ...string) ([]byte, error) {
			if args[0] == "list-units" {
				return []byte(`[{"unit":"nginx.service","load":"loaded","active":"active","sub":"running","description":"web"}]`), nil
			}
			if args[0] == "show" {
				return []byte("Id=nginx.service\nLoadState=loaded\nActiveState=active\nSubState=running\nUnitFileState=enabled\n"), nil
			}
			t.Fatalf("unexpected args: %v", args)
			return nil, nil
		},
	}

	units, err := lister.ListUnits(context.Background(), StateFilterRunning)
	if err != nil || len(units) != 1 || units[0].Name != "nginx.service" {
		t.Fatalf("ListUnits = %+v, err = %v", units, err)
	}
	detail, err := lister.ShowUnit(context.Background(), "nginx.service")
	if err != nil || detail.UnitFileState != "enabled" {
		t.Fatalf("ShowUnit detail = %+v, err = %v", detail, err)
	}
}

func TestSystemctlListerShowMissingUnit(t *testing.T) {
	t.Parallel()
	lister := &SystemctlLister{
		binary: "systemctl",
		runner: func(_ context.Context, _ string, args ...string) ([]byte, error) {
			return []byte("Id=ghost.service\nLoadState=not-found\nActiveState=inactive\nSubState=dead\n"), nil
		},
	}
	_, err := lister.ShowUnit(context.Background(), "ghost.service")
	if !errors.Is(err, ErrUnitNotFound) {
		t.Fatalf("ShowUnit() error = %v, want ErrUnitNotFound", err)
	}
}
