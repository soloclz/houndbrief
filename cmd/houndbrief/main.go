package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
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
	c := config{format: "text"}
	flagSet.Func("format", "output format: text|md|json", func(s string) error {
		switch s {
		case "text", "md", "json":
		default:
			return fmt.Errorf("unknown format %q (want text, md, or json)", s)
		}
		c.format = s
		return nil
	})
	setOutput := func(s string) error {
		if strings.HasPrefix(s, "-") && s != "-" {
			return errors.New("expected a file path, got an option")
		}
		c.output = s
		return nil
	}
	flagSet.Func("o", "output path", setOutput)
	flagSet.Func("output", "output path", setOutput)

	paths := []string{}
	var after []string
	index := slices.Index(args, "--")
	if index >= 0 {
		after = append(after, args[index+1:]...)
		args = args[:index]
	}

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

	paths = append(paths, after...)

	if len(paths) == 0 {
		return config{}, errors.New("missing collection path")
	}

	if len(paths) > 1 {
		return config{}, fmt.Errorf("expected one collection path, got %d: %q", len(paths), paths)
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
