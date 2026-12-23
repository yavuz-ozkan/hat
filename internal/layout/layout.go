package layout

import (
	"os"
	"path/filepath"
)

type Layout struct {
	Home       string
	ConfigFile string
	UsageDir   string
}

type UserDirs struct {
	Config string
	Cache  string
}

func ForHome(home string, dirs UserDirs) Layout {
	return Layout{
		Home:       home,
		ConfigFile: filepath.Join(dirs.Config, "hat", "config.json"),
		UsageDir:   filepath.Join(dirs.Cache, "hat", "usage"),
	}
}

func Current() (Layout, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Layout{}, err
	}
	configDir, err := os.UserConfigDir()
	if err != nil {
		return Layout{}, err
	}
	cacheDir, err := os.UserCacheDir()
	if err != nil {
		return Layout{}, err
	}
	return ForHome(home, UserDirs{Config: configDir, Cache: cacheDir}), nil
}

// UsageFile is where the plan limits an account saw are kept, under the name
// its tool's home gives the record.
func (l Layout) UsageFile(record string) string {
	return filepath.Join(l.UsageDir, record+".json")
}
