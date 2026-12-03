// Package buildinfo lets a Go service say which build it is, so a deploy can be
// proven rather than assumed: GET /version.json returns the commit, ref and
// pipeline the binary was built from, and when.
//
// It is the Go twin of cloistr-space/scripts/buildVersion.ts and returns the
// same JSON shape, {commit, ref, pipeline, builtAt}. The values are injected at
// link time; the ldflags command in this package prints the flags:
//
//	LDF=$(go run git.aegis-hq.xyz/coldforge/cloistr-common/buildinfo/ldflags -require) && \
//	  go build -ldflags "$LDF" ./cmd/server
//
// A value that was not injected is reported as "unknown", never as something
// plausible: a probe comparing SHAs must be able to tell "this build does not
// know what it is" from "this is the build you wanted".
package buildinfo

import (
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"runtime/debug"
)

// Path is this package's import path, the prefix of every -X flag.
const Path = "git.aegis-hq.xyz/coldforge/cloistr-common/buildinfo"

// Unknown is reported for any value the build did not provide.
const Unknown = "unknown"

// Set at link time with -ldflags "-X <Path>.Commit=...". Use the ldflags
// command rather than writing the flags by hand: -X on a misspelled name is
// silently ignored.
var (
	Commit   string
	Ref      string
	Pipeline string
	BuiltAt  string
)

// Version is the build identity, field for field the same as Space's
// BuildVersion.
type Version struct {
	// Commit is the full 40-character commit SHA, or "unknown".
	Commit string `json:"commit"`
	// Ref is the branch or tag, or "unknown".
	Ref string `json:"ref"`
	// Pipeline is the CI pipeline id, "local" for a build outside CI, or "unknown".
	Pipeline string `json:"pipeline"`
	// BuiltAt is the ISO 8601 build time, or "unknown".
	BuiltAt string `json:"builtAt"`
}

var shaRe = regexp.MustCompile(`^[0-9a-f]{40}$`)

// Get returns this binary's build identity. Commit is always a full SHA or
// "unknown". When no commit was injected it falls back to the VCS stamp the Go
// toolchain embeds when it builds inside a git checkout (absent in most Docker
// builds, which exclude .git); that is the real commit, not a guess.
func Get() Version {
	commit := Commit
	if commit == "" {
		commit = vcsRevision()
	}
	if !shaRe.MatchString(commit) {
		commit = Unknown
	}
	return Version{
		Commit:   commit,
		Ref:      orUnknown(Ref),
		Pipeline: orUnknown(Pipeline),
		BuiltAt:  orUnknown(BuiltAt),
	}
}

func orUnknown(s string) string {
	if s == "" {
		return Unknown
	}
	return s
}

func vcsRevision() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	for _, s := range info.Settings {
		if s.Key == "vcs.revision" {
			return s.Value
		}
	}
	return ""
}

// Check returns an error when this binary does not know its commit. A service
// can call it at startup to refuse to run unidentified, though failing the
// build with `ldflags -require` catches it earlier.
func Check() error {
	if Get().Commit == Unknown {
		return errors.New("buildinfo: this binary does not know its commit; build it with the flags from " +
			Path + "/ldflags")
	}
	return nil
}

// Handler serves Get() as JSON for GET and HEAD, uncached. Mount it at
// /version.json.
func Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		body, err := json.MarshalIndent(Get(), "", "  ")
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		h := w.Header()
		h.Set("Content-Type", "application/json")
		h.Set("Cache-Control", "no-cache, no-store, must-revalidate")
		w.WriteHeader(http.StatusOK)
		if r.Method == http.MethodGet {
			_, _ = w.Write(append(body, '\n'))
		}
	})
}
