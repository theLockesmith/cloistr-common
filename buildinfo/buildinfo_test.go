package buildinfo

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const sha = "0123456789abcdef0123456789abcdef01234567"

// inject sets the link-time variables for one test, as -ldflags -X would.
func inject(t *testing.T, commit, ref, pipeline, builtAt string) {
	t.Helper()
	old := [4]string{Commit, Ref, Pipeline, BuiltAt}
	Commit, Ref, Pipeline, BuiltAt = commit, ref, pipeline, builtAt
	t.Cleanup(func() { Commit, Ref, Pipeline, BuiltAt = old[0], old[1], old[2], old[3] })
}

func TestJSONFieldNamesMatchSpace(t *testing.T) {
	// cloistr-space/scripts/buildVersion.ts, interface BuildVersion:
	// { commit, ref, pipeline, builtAt }. A probe reads both, so the names and
	// their order must be identical.
	b, err := json.Marshal(Version{Commit: "c", Ref: "r", Pipeline: "p", BuiltAt: "b"})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"commit":"c","ref":"r","pipeline":"p","builtAt":"b"}`
	if string(b) != want {
		t.Errorf("JSON = %s, want %s", b, want)
	}
}

func TestGet_Injected(t *testing.T) {
	inject(t, sha, "master", "35271", "2026-12-02T10:00:00.000Z")
	want := Version{Commit: sha, Ref: "master", Pipeline: "35271", BuiltAt: "2026-12-02T10:00:00.000Z"}
	if got := Get(); got != want {
		t.Errorf("Get() = %+v, want %+v", got, want)
	}
}

func TestGet_NothingInjectedSaysUnknown(t *testing.T) {
	// A test binary carries no VCS stamp, so there is nothing to fall back to.
	inject(t, "", "", "", "")
	want := Version{Commit: Unknown, Ref: Unknown, Pipeline: Unknown, BuiltAt: Unknown}
	if got := Get(); got != want {
		t.Errorf("Get() = %+v, want %+v", got, want)
	}
}

func TestGet_CommitIsAlwaysAShaOrUnknown(t *testing.T) {
	// The load-bearing invariant, carried from Space: anything else (a short
	// hash, an empty string, an error message) would be compared against an
	// expected SHA and reported as a mismatch on a deploy that was fine.
	for _, c := range []string{"", "abc123", "HEAD", sha + "x", strings.ToUpper(sha), "fatal: not a git repository"} {
		inject(t, c, "master", "1", "now")
		if got := Get().Commit; got != Unknown {
			t.Errorf("Commit %q reported as %q, want %q", c, got, Unknown)
		}
	}
}

func TestCheck(t *testing.T) {
	inject(t, "", "", "", "")
	if err := Check(); err == nil {
		t.Error("Check() with no commit: want error")
	}
	inject(t, sha, "master", "1", "now")
	if err := Check(); err != nil {
		t.Errorf("Check() with a commit: %v", err)
	}
}

func TestHandler(t *testing.T) {
	inject(t, sha, "master", "35271", "2026-12-02T10:00:00.000Z")
	h := Handler()

	for _, method := range []string{http.MethodGet, http.MethodHead} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(method, "/version.json", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status %d", method, rec.Code)
		}
		if cc := rec.Header().Get("Cache-Control"); !strings.Contains(cc, "no-store") {
			t.Errorf("%s: Cache-Control = %q, want no-store", method, cc)
		}
		if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
			t.Errorf("%s: Content-Type = %q", method, ct)
		}
		if method == http.MethodHead {
			if rec.Body.Len() != 0 {
				t.Errorf("HEAD: body %q, want empty", rec.Body.String())
			}
			continue
		}
		var got Version
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatalf("body %q: %v", rec.Body.String(), err)
		}
		if got != Get() {
			t.Errorf("body = %+v, want %+v", got, Get())
		}
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/version.json", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST: status %d, want 405", rec.Code)
	}
}

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func noGit(...string) (string, error) { return "", exec.ErrNotFound }

var fixedNow = time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)

func TestLDFlags_FromCI(t *testing.T) {
	got, err := LDFlags(env(map[string]string{
		"CI_COMMIT_SHA": sha, "CI_COMMIT_REF_NAME": "master", "CI_PIPELINE_ID": "35271",
	}), fixedNow, noGit, true)
	if err != nil {
		t.Fatalf("LDFlags: %v", err)
	}
	for _, want := range []string{
		"-X '" + Path + ".Commit=" + sha + "'",
		"-X '" + Path + ".Ref=master'",
		"-X '" + Path + ".Pipeline=35271'",
		"-X '" + Path + ".BuiltAt=2026-12-02T10:00:00.000Z'",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("LDFlags = %s\nmissing %s", got, want)
		}
	}
}

func TestLDFlags_LocalBuild(t *testing.T) {
	// No CI: the commit comes from git when there is one, and the pipeline is
	// marked "local" rather than guessed, as in Space.
	git := func(args ...string) (string, error) {
		switch strings.Join(args, " ") {
		case "rev-parse HEAD":
			return sha + "\n", nil
		case "rev-parse --abbrev-ref HEAD":
			return "feat/x\n", nil
		}
		return "", exec.ErrNotFound
	}
	got, err := LDFlags(env(nil), fixedNow, git, false)
	if err != nil {
		t.Fatalf("LDFlags: %v", err)
	}
	for _, want := range []string{".Commit=" + sha + "'", ".Ref=feat/x'", ".Pipeline=local'"} {
		if !strings.Contains(got, want) {
			t.Errorf("LDFlags = %s\nmissing %s", got, want)
		}
	}
}

func TestLDFlags_UnknownCommit(t *testing.T) {
	// Not required (a local build without git): allowed, and says unknown.
	got, err := LDFlags(env(nil), fixedNow, noGit, false)
	if err != nil {
		t.Fatalf("LDFlags not required: %v", err)
	}
	if !strings.Contains(got, ".Commit="+Unknown+"'") {
		t.Errorf("LDFlags = %s, want Commit=unknown", got)
	}

	// Required, or running in CI: refused.
	if _, err := LDFlags(env(nil), fixedNow, noGit, true); err == nil {
		t.Error("required, no commit: want error")
	}
	if _, err := LDFlags(env(map[string]string{"CI": "true"}), fixedNow, noGit, false); err == nil {
		t.Error("CI set, no commit: want error")
	}
	// A malformed SHA is no better than none.
	if _, err := LDFlags(env(map[string]string{"CI_COMMIT_SHA": "abc123"}), fixedNow, noGit, true); err == nil {
		t.Error("required, short commit: want error")
	}
}

func TestLDFlags_RefusesUnquotableValues(t *testing.T) {
	if _, err := LDFlags(env(map[string]string{
		"CI_COMMIT_SHA": sha, "CI_COMMIT_REF_NAME": "it's",
	}), fixedNow, noGit, true); err == nil {
		t.Error("ref with a quote: want error")
	}
}

func TestEndToEnd_LinkedBinaryServesTheInjectedBuild(t *testing.T) {
	// Builds a real binary with the flags the ldflags command prints, so a
	// wrong variable path (which -X ignores silently) fails here.
	if testing.Short() {
		t.Skip("builds a binary")
	}
	flags, err := LDFlags(env(map[string]string{
		"CI_COMMIT_SHA": sha, "CI_COMMIT_REF_NAME": "master", "CI_PIPELINE_ID": "35271",
	}), fixedNow, noGit, true)
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(t.TempDir(), "printversion")
	build := exec.Command("go", "build", "-ldflags", flags, "-o", bin, "./testdata/printversion")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	out, err := exec.Command(bin).Output()
	if err != nil {
		t.Fatal(err)
	}
	var got Version
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatalf("output %q: %v", out, err)
	}
	want := Version{Commit: sha, Ref: "master", Pipeline: "35271", BuiltAt: "2026-12-02T10:00:00.000Z"}
	if got != want {
		t.Errorf("linked binary reports %+v, want %+v", got, want)
	}
	if !shaRe.MatchString(got.Commit) {
		t.Errorf("commit %q is not a sha", got.Commit)
	}
	_ = os.Remove(bin)
}
