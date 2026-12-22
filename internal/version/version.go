// Package version reports build version, commit and build time for Nordveil services.
package version

import (
	"bufio"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
)

// Version, Commit and Built may be overridden at link time with -ldflags "-X".
var (
	Version = "0.5.0"
	Commit  = ""
	Built   = ""
)

const unknown = "unknown"

// Info is what a running service reports about its own build.
type Info struct {
	Name      string `json:"name"`
	Version   string `json:"version"`
	Commit    string `json:"commit"`
	Built     string `json:"built"`
	GoVersion string `json:"goVersion"`
}

var (
	readBuildInfo = debug.ReadBuildInfo
	getwd         = os.Getwd

	once   sync.Once
	cached Info
)

// Current returns the build information for the named service, caching the resolved commit/built once.
func Current(name string) Info {
	once.Do(func() { cached = resolve() })
	out := cached
	out.Name = name
	return out
}

func resetForTest() {
	once = sync.Once{}
	cached = Info{}
}

func resolve() Info {
	info := Info{
		Version:   Version,
		Commit:    strings.TrimSpace(Commit),
		Built:     strings.TrimSpace(Built),
		GoVersion: runtime.Version(),
	}
	if info.Commit == "" || info.Built == "" {
		if bi, ok := readBuildInfo(); ok {
			for _, s := range bi.Settings {
				switch s.Key {
				case "vcs.revision":
					if info.Commit == "" && s.Value != "" {
						info.Commit = s.Value
					}
				case "vcs.time":
					if info.Built == "" && s.Value != "" {
						info.Built = s.Value
					}
				}
			}
		}
	}
	if info.Commit == "" {
		if dir, err := getwd(); err == nil {
			if c := checkoutCommit(dir); c != "" {
				info.Commit = c
			}
		}
	}
	if info.Commit == "" {
		info.Commit = unknown
	} else if len(info.Commit) > 7 {
		info.Commit = info.Commit[:7]
	}
	if info.Built == "" {
		info.Built = unknown
	}
	return info
}

// checkoutCommit walks upward from dir looking for .git/HEAD and resolves refs from files only.
func checkoutCommit(dir string) string {
	for {
		headPath := filepath.Join(dir, ".git", "HEAD")
		data, err := os.ReadFile(headPath)
		if err == nil {
			line := strings.TrimSpace(string(data))
			if ref, ok := strings.CutPrefix(line, "ref:"); ok {
				ref = strings.TrimSpace(ref)
				return readRef(filepath.Join(dir, ".git"), ref)
			}
			return line
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

func readRef(gitDir, ref string) string {
	if p := filepath.Join(gitDir, filepath.FromSlash(ref)); strings.HasPrefix(filepath.Clean(p), filepath.Clean(gitDir)) {
		if data, err := os.ReadFile(p); err == nil {
			return strings.TrimSpace(string(data))
		}
	}
	f, err := os.Open(filepath.Join(gitDir, "packed-refs"))
	if err != nil {
		return ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "^") {
			continue
		}
		parts := strings.Fields(line)
		if len(parts) == 2 && parts[1] == ref {
			return parts[0]
		}
	}
	return ""
}

// Handler answers GET /version with JSON build information.
func Handler(name string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(Current(name))
	}
}
