package manager

import (
	"os"
	"path/filepath"
	"testing"
)

func TestClearCoreDataKeepsGeodata(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"geoip.metadb", "geosite.dat"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("geo"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(dir, "rules"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "rules", "cache.srs"), []byte("rules"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"cache.db", "config.yaml"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("runtime"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	if err := clearCoreDataKeepGeodata(dir); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"geoip.metadb", "geosite.dat", "rules/cache.srs"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("%s should be kept: %v", name, err)
		}
	}
	for _, name := range []string{"cache.db", "config.yaml"} {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Errorf("%s should be removed, stat err=%v", name, err)
		}
	}
}
