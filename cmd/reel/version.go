package main

import (
	"context"
	"fmt"
	"io"
	"runtime/debug"
)

var version = ""

func runVersion(_ context.Context, _ []string, stdout io.Writer, _ io.Writer) int {
	fmt.Fprintln(stdout, "reel "+resolveVersion())
	return 0
}

func resolveVersion() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return info.Main.Version
	}
	return "(devel)"
}
