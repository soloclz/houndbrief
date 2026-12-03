package main

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"slices"
	"strings"

	"github.com/soloclz/houndbrief/internal/collection"
	"github.com/soloclz/houndbrief/internal/report"
)

const usage = "usage: houndbrief [--format text|json] [-o FILE] <collection>\n" + "       houndbrief --version"

type config struct {
	path    string
	format  string
	output  string
	version bool
}

func parseArgs(args []string) (config, error) {
	flagSet := flag.NewFlagSet("houndbrief", flag.ContinueOnError)
	flagSet.SetOutput(io.Discard)
	c := config{format: "text"}
	flagSet.Func("format", "output format: text|json", func(s string) error {
		switch s {
		case "text", "json":
		default:
			return fmt.Errorf("unknown format %q (want text or json)", s)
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
	flagSet.BoolVar(&c.version, "version", false, "print the version")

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

	if c.version {
		return c, nil
	}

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
	cfg, err := parseArgs(args)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprintln(stdout, usage)
			return 0
		}
		fmt.Fprintln(stderr, err)
		fmt.Fprintln(stderr, usage)
		return 2
	}

	if cfg.version {
		info, ok := debug.ReadBuildInfo()
		version := "(devel)"
		if ok {
			version = info.Main.Version
		}
		fmt.Fprintf(stdout, "houndbrief %s\n", version)
		return 0
	}

	if cfg.output != "-" && sameFile(cfg.path, cfg.output) {
		fmt.Fprintf(stderr, "houndbrief: output file %s is the collection %s; write the report to another file\n", cfg.output, cfg.path)
		return 1
	}

	c, err := load(cfg.path)
	if err != nil {
		fmt.Fprintf(stderr, "houndbrief: %v\n", err)
		return 1
	}
	r := report.Build(c)
	var result []byte

	switch cfg.format {
	case "json":
		result, err = json.Marshal(r, json.Deterministic(true), jsontext.WithIndent("  "))
		if err != nil {
			fmt.Fprintf(stderr, "houndbrief: %v\n", err)
			return 1
		}
		result = append(result, '\n')
	case "text":
		var buf bytes.Buffer
		err = r.WriteText(&buf)
		if err != nil {
			fmt.Fprintf(stderr, "houndbrief: %v\n", err)
			return 1
		}
		result = buf.Bytes()
	}
	if cfg.output == "" || cfg.output == "-" {
		_, err := stdout.Write(result)
		if err != nil {
			fmt.Fprintf(stderr, "houndbrief: %v\n", err)
			return 1
		}
	} else {
		if err := os.WriteFile(cfg.output, result, 0o644); err != nil {
			fmt.Fprintf(stderr, "houndbrief: %v\n", err)
			return 1
		}
	}

	return 0
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func load(path string) (collection.Collection, error) {
	src, err := collection.Open(path)
	if err != nil {
		return collection.Collection{}, err
	}
	defer src.Close()
	return collection.Load(src)
}

func sameFile(path1, path2 string) bool {
	info1, err := os.Stat(path1)
	if err != nil {
		return false
	}

	info2, err := os.Stat(path2)
	if err != nil {
		return false
	}

	return os.SameFile(info1, info2)
}
