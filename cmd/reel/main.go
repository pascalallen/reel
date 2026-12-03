package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
)

type subcommand struct {
	name    string
	summary string
	run     func(ctx context.Context, args []string, stdout io.Writer, stderr io.Writer) int
}

var subcommands = []subcommand{
	{name: "version", summary: "print the version", run: runVersion},
	{name: "validate", summary: "check a storyboard and list every problem", run: runValidate},
	{name: "render", summary: "render a storyboard to an MP4 or a GIF", run: runRender},
	{name: "still", summary: "write a Frame or one Still per Cue as PNG", run: runStill},
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

func run(ctx context.Context, args []string, stdout io.Writer, stderr io.Writer) int {
	if len(args) == 0 {
		usage(stderr)
		return 2
	}
	if args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		usage(stdout)
		return 0
	}
	for _, c := range subcommands {
		if c.name == args[0] {
			return c.run(ctx, args[1:], stdout, stderr)
		}
	}
	fmt.Fprintf(stderr, "reel: unknown command %q\n\n", args[0])
	usage(stderr)
	return 2
}

func usage(w io.Writer) {
	fmt.Fprintln(w, "reel turns a storyboard into a short explainer video.")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Usage: reel <command> [flags] <storyboard.yaml>")
	fmt.Fprintln(w)
	for _, c := range subcommands {
		fmt.Fprintf(w, "  %-10s %s\n", c.name, c.summary)
	}
}
