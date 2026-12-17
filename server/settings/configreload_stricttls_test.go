package settings_test

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/settings"
)

func TestSettingsFromConfig_StrictTLSIsInverted(t *testing.T) {
	t.Parallel()
	if (settings.Settings{}).WebStrictTLSOff {
		t.Error("zero Settings must keep strict mode on")
	}
	cfg := config.Default()
	if settings.FromConfig(cfg).WebStrictTLSOff {
		t.Error("default config must keep strict mode on")
	}
	cfg.Server.Web.StrictTLS = false
	if !settings.FromConfig(cfg).WebStrictTLSOff {
		t.Error("strict-tls=false must set WebStrictTLSOff")
	}
}

func TestConfigReload_StrictTLSIsLive(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	path := filepath.Join(t.TempDir(), "config.json")
	h := servertest.StartWithStore(t, store, servertest.WithConfigFile(path))
	servertest.WriteConfig(t, path, store, nil)
	if res := reload(t, h); res.Refused {
		t.Fatalf("baseline = %+v", res)
	}

	servertest.WriteConfig(t, path, store, map[string]any{"server": map[string]any{"web": map[string]any{"strict-tls": false}}})
	res := reload(t, h)
	if !slices.Contains(res.Changed, "server.web.strict-tls") {
		t.Errorf("reload = %+v, want server.web.strict-tls changed", res)
	}
}
