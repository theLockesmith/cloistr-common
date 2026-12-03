package buildinfo

import (
	"fmt"
	"strings"
	"time"
)

// LDFlags returns the -ldflags string that injects the build identity, read
// from GitLab CI's variables (CI_COMMIT_SHA, CI_COMMIT_REF_NAME,
// CI_PIPELINE_ID), falling back to git, then to "unknown".
//
// When require is true, or CI is set in the environment, an unknown commit is
// an error: a deployable artifact that cannot identify itself defeats the
// deploy check, and failing the build is louder and cheaper than finding out
// at verification time.
//
// getenv and git are parameters for testing; the ldflags command passes
// os.Getenv and a wrapper that runs git.
func LDFlags(getenv func(string) string, now time.Time, git func(args ...string) (string, error), require bool) (string, error) {
	fromGit := func(args ...string) string {
		out, err := git(args...)
		if err != nil {
			return ""
		}
		return strings.TrimSpace(out)
	}

	commit := getenv("CI_COMMIT_SHA")
	if commit == "" {
		commit = fromGit("rev-parse", "HEAD")
	}
	if !shaRe.MatchString(commit) {
		if require || getenv("CI") != "" {
			return "", fmt.Errorf("build refused: no commit SHA (CI_COMMIT_SHA is %q and git gave none); "+
				"an artifact with an unknown commit cannot be verified after rollout", getenv("CI_COMMIT_SHA"))
		}
		commit = Unknown
	}

	ref := getenv("CI_COMMIT_REF_NAME")
	if ref == "" {
		ref = fromGit("rev-parse", "--abbrev-ref", "HEAD")
	}
	pipeline := getenv("CI_PIPELINE_ID")
	if pipeline == "" {
		pipeline = "local"
	}

	vars := []struct{ name, value string }{
		{"Commit", commit},
		{"Ref", orUnknown(ref)},
		{"Pipeline", pipeline},
		// Same format as JavaScript's toISOString, which Space uses.
		{"BuiltAt", now.UTC().Format("2006-01-02T15:04:05.000Z")},
	}
	flags := make([]string, 0, len(vars))
	for _, v := range vars {
		if strings.ContainsAny(v.value, "'\"\n") {
			return "", fmt.Errorf("build refused: %s value %q contains a quote or newline", v.name, v.value)
		}
		flags = append(flags, fmt.Sprintf("-X '%s.%s=%s'", Path, v.name, v.value))
	}
	return strings.Join(flags, " "), nil
}
