package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
)

const usage = "usage: houndbrief [--format text|md|json] [-o FILE] <collection>"

type config struct {
	path   string
	format string
	output string
}

func parseArgs(args []string) (config, error) {
	flagSet := flag.NewFlagSet("houndbrief", flag.ContinueOnError)
	flagSet.SetOutput(io.Discard)
	c := config{}
	flagSet.StringVar(&c.format, "format", "text", "format: text|md|json")
	flagSet.StringVar(&c.output, "o", "", "output path")
	flagSet.StringVar(&c.output, "output", "", "output path")

	paths := []string{}
	for {
		if err := flagSet.Parse(args); err != nil {
			return config{}, err
		}
		if flagSet.NArg() == 0 {
			break
		}

		paths = append(paths, flagSet.Arg(0))
		args = flagSet.Args()[1:]
	}

	if len(paths) == 0 {
		return config{}, errors.New("missing collection path")
	}

	if len(paths) > 1 {
		return config{}, fmt.Errorf("expected one collection path, got %d: %q", len(paths), paths)
	}

	switch c.format {
	case "text", "md", "json":
	default:
		return config{}, fmt.Errorf("unknown format %q (want text, md, or json)", c.format)
	}

	c.path = paths[0]
	return c, nil
}

func run(args []string, stdout, stderr io.Writer) int {
	_, err := parseArgs(args)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprintln(stdout, usage)
			return 0
		}
		fmt.Fprintln(stderr, err)
		fmt.Fprintln(stderr, usage)
		return 2
	}

	return 0
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}
