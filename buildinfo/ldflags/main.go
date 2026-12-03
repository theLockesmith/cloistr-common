// Command ldflags prints the -ldflags that inject a Go service's build identity
// for package buildinfo. With -require (or when CI is set) it exits 1 instead
// when the commit is unknown, which fails the build.
//
//	LDF=$(go run git.aegis-hq.xyz/coldforge/cloistr-common/buildinfo/ldflags -require) && \
//	  go build -ldflags "$LDF" ./cmd/server
//
// Assign to a variable first, as above: a failing $(...) inside the go build
// arguments does not stop the shell.
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"time"

	"git.aegis-hq.xyz/coldforge/cloistr-common/buildinfo"
)

func main() {
	require := flag.Bool("require", false, "exit 1 if the commit is unknown")
	flag.Parse()

	git := func(args ...string) (string, error) {
		out, err := exec.Command("git", args...).Output()
		return string(out), err
	}
	flags, err := buildinfo.LDFlags(os.Getenv, time.Now(), git, *require)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(flags)
}
