// Command specctl checks deployment specs and shows the chart values they become (M7).
// A developer and CI tool, not a service: it is never built into an image. See README.md.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/moheddine-belhaj/mycloud/backend/internal/deployspec"
)

const usage = `usage:
  specctl validate FILE...                              check specs ("-" = stdin)
  specctl render -user USER [-env E] [-revision R] [-chart C] FILE   print chart values as JSON (C: app, base, all)
  specctl schema                                         print the spec's JSON Schema`

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// run dispatches a subcommand; separate from main so tests can call it.
func run(args []string, stdin io.Reader, stdout io.Writer) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	switch args[0] {
	case "validate":
		return validate(args[1:], stdin, stdout)
	case "render":
		return render(args[1:], stdin, stdout)
	case "schema":
		_, err := stdout.Write(deployspec.Schema())
		return err
	default:
		return errors.New(usage)
	}
}

// validate parses every file and reports each result; it fails if any spec is invalid.
func validate(files []string, stdin io.Reader, stdout io.Writer) error {
	if len(files) == 0 {
		return errors.New(usage)
	}
	failed := 0
	for _, f := range files {
		if _, err := parseFile(f, stdin); err != nil {
			failed++
			fmt.Fprintf(stdout, "FAIL %s\n", f)
			printErrors(stdout, err)
			continue
		}
		fmt.Fprintf(stdout, "ok   %s\n", f)
	}
	if failed > 0 {
		return fmt.Errorf("%d of %d specs invalid", failed, len(files))
	}
	return nil
}

// render prints the values of one chart (or both) for a spec, owner and revision.
func render(args []string, stdin io.Reader, stdout io.Writer) error {
	fs := flag.NewFlagSet("render", flag.ContinueOnError)
	user := fs.String("user", "", "owner of the app (from the session in deploy-api)")
	revision := fs.String("revision", "1", "rollout revision")
	env := fs.String("env", "", `platform environment: "" (prod), dev or qa`)
	chart := fs.String("chart", "all", "app, base or all")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New(usage)
	}
	spec, err := parseFile(fs.Arg(0), stdin)
	if err != nil {
		return err
	}
	rel, err := deployspec.Render(spec, *user, *env, *revision)
	if err != nil {
		return err
	}
	var out any
	switch *chart {
	case "app":
		out = rel.App
	case "base":
		out = rel.Base
	case "all":
		out = rel
	default:
		return fmt.Errorf("-chart must be app, base or all, not %q", *chart)
	}
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}

// parseFile reads a spec from a file, or from stdin for "-".
func parseFile(name string, stdin io.Reader) (*deployspec.Spec, error) {
	var data []byte
	var err error
	if name == "-" {
		data, err = io.ReadAll(io.LimitReader(stdin, deployspec.MaxSize+1))
	} else {
		data, err = os.ReadFile(name)
	}
	if err != nil {
		return nil, err
	}
	return deployspec.Parse(data)
}

// printErrors lists each rule violation on its own line.
func printErrors(w io.Writer, err error) {
	var errs deployspec.Errors
	if !errors.As(err, &errs) {
		fmt.Fprintf(w, "     %v\n", err)
		return
	}
	for _, fe := range errs {
		path := fe.Path
		if path == "" {
			path = "(spec)"
		}
		fmt.Fprintf(w, "     %s: %s\n", path, fe.Message)
	}
}
