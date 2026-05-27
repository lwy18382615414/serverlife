package nginx

import (
	"context"
	"testing"
)

func TestFixtureLister_List(t *testing.T) {
	t.Parallel()

	lister := NewFixtureLister()
	sites, err := lister.ListSites(context.Background())
	if err != nil {
		t.Fatalf("failed to list sites: %v", err)
	}

	if len(sites) != 4 {
		t.Fatalf("expected 4 sites, got %d", len(sites))
	}

	foundExample := false
	for _, s := range sites {
		if s.Filename == "example.com.conf" {
			foundExample = true
			if !s.SSL {
				t.Error("expected example.com to have SSL enabled")
			}
			if s.Root != "/var/www/example" {
				t.Errorf("expected root /var/www/example, got %q", s.Root)
			}
			if len(s.Ports) != 2 {
				t.Errorf("expected 2 ports, got %d", len(s.Ports))
			}
		}
	}

	if !foundExample {
		t.Error("expected to find example.com site")
	}
}

func TestFixtureLister_Get(t *testing.T) {
	t.Parallel()

	lister := NewFixtureLister()
	config, err := lister.GetSiteConfig(context.Background(), "api.example.com.conf")
	if err != nil {
		t.Fatalf("failed to get site config: %v", err)
	}

	if config == "" {
		t.Error("expected non-empty config text")
	}

	if !stringsContains(config, "proxy_pass http://127.0.0.1:9090;") {
		t.Error("expected proxy_pass target in config content")
	}
}

func TestFixtureLister_GetNotFound(t *testing.T) {
	t.Parallel()

	lister := NewFixtureLister()
	_, err := lister.GetSiteConfig(context.Background(), "non-existent.conf")
	if err != ErrSiteNotFound {
		t.Fatalf("expected ErrSiteNotFound, got %v", err)
	}
}

func TestParseNginxConfig(t *testing.T) {
	t.Parallel()

	configText := `
server {
    listen 8080;
    listen [::]:8080;
    listen 4433 ssl;
    server_name myapp.local api.myapp.local;

    ssl_certificate /var/lib/certs/cert.pem;
    root /opt/myapp/public;

    location /api/ {
        proxy_pass http://127.0.0.1:5000;
    }
}
`

	domains, ports, ssl, sslCertPath, proxyPass, root := parseNginxConfig(configText)

	if !ssl {
		t.Error("expected ssl to be true")
	}
	if sslCertPath != "/var/lib/certs/cert.pem" {
		t.Errorf("expected sslCertPath /var/lib/certs/cert.pem, got %q", sslCertPath)
	}
	if root != "/opt/myapp/public" {
		t.Errorf("expected root /opt/myapp/public, got %q", root)
	}

	// Verify domains
	domainMap := make(map[string]bool)
	for _, d := range domains {
		domainMap[d] = true
	}
	if !domainMap["myapp.local"] || !domainMap["api.myapp.local"] {
		t.Errorf("missing expected domains in %v", domains)
	}

	// Verify ports
	portMap := make(map[int]bool)
	for _, p := range ports {
		portMap[p] = true
	}
	if !portMap[8080] || !portMap[4433] {
		t.Errorf("missing expected ports in %v", ports)
	}

	// Verify proxy targets
	if len(proxyPass) != 1 || proxyPass[0] != "http://127.0.0.1:5000" {
		t.Errorf("unexpected proxy targets %v", proxyPass)
	}
}

func stringsContains(s, substr string) bool {
	return len(s) >= len(substr) && s[0:len(substr)] == substr || len(s) > len(substr) && (s[1:] == substr || stringsContains(s[1:], substr))
}

func TestFixtureLister_Mutations(t *testing.T) {
	t.Parallel()

	lister := NewFixtureLister()

	// Test UpdateSiteConfig (adding new site)
	newConfig := `server {
    listen 80;
    server_name new.example.com;
    root /var/www/new;
}`
	err := lister.UpdateSiteConfig(context.Background(), "new.example.com.conf", newConfig)
	if err != nil {
		t.Fatalf("failed to update site config: %v", err)
	}

	config, _ := lister.GetSiteConfig(context.Background(), "new.example.com.conf")
	if config != newConfig {
		t.Errorf("expected config %q, got %q", newConfig, config)
	}

	sites, _ := lister.ListSites(context.Background())
	foundNew := false
	for _, s := range sites {
		if s.Filename == "new.example.com.conf" {
			foundNew = true
			if s.Name != "new.example.com" {
				t.Errorf("expected name new.example.com, got %q", s.Name)
			}
			if s.Root != "/var/www/new" {
				t.Errorf("expected root /var/www/new, got %q", s.Root)
			}
		}
	}
	if !foundNew {
		t.Error("expected to find new site new.example.com.conf")
	}

	// Test DeleteSite
	err = lister.DeleteSite(context.Background(), "new.example.com.conf")
	if err != nil {
		t.Fatalf("failed to delete site config: %v", err)
	}

	_, err = lister.GetSiteConfig(context.Background(), "new.example.com.conf")
	if err != ErrSiteNotFound {
		t.Errorf("expected ErrSiteNotFound, got %v", err)
	}
}
