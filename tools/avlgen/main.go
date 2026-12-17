package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"time"
)

// defaultAPI is the MediaWiki API endpoint of the Teltonika wiki.
const defaultAPI = "https://wiki.teltonika-gps.com/api.php"

func main() {
	os.Exit(realMain())
}

// realMain runs the tool and returns the process exit code.
func realMain() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdout); err != nil {
		sayln(os.Stderr, "avlgen:", err)
		return 1
	}
	return 0
}

// say writes formatted progress output; a failed write to a terminal is not
// worth aborting a download for.
func say(w io.Writer, format string, args ...any) { _, _ = fmt.Fprintf(w, format, args...) }

// sayln is the Fprintln counterpart of say.
func sayln(w io.Writer, args ...any) { _, _ = fmt.Fprintln(w, args...) }

// run dispatches the subcommand named by args[0].
func run(ctx context.Context, args []string, stdout io.Writer) error {
	const usage = "usage: avlgen fetch [-source auto|raw|view] [-out dir] [-api url] [-delay d] [-retries n] [-dry-run]\n" +
		"       avlgen fetch-extra [-out dir] [-api url] [-delay d] [-retries n] [-dry-run]\n" +
		"       avlgen templates [-in dir] [-out file|-]\n" +
		"       avlgen parse [-in dir] [-out dir] [-anomalies file]\n" +
		"       avlgen search [-fetch] [-out dir] [-api url] [-delay d] [-retries n] [-dry-run]\n" +
		"       avlgen history [-title t] [-pick largest] [-rev ids] [-format wikitext|html|both] [-out dir] [-dry-run]\n" +
		"       avlgen parse-flags [-in dir] [-out dir] [-require ids]\n" +
		"       avlgen genmodel [-spec dir] [-out file]\n" +
		"       avlgen genparams [-spec dir] [-out dir] [-report file]\n" +
		"       avlgen genflags [-spec dir] [-out dir] [-report file]\n" +
		"       avlgen stats [-spec dir]"
	if len(args) == 0 {
		return errors.New(usage)
	}
	switch args[0] {
	case "fetch":
		return runFetch(ctx, args[1:], stdout)
	case "fetch-extra":
		return runFetchExtra(ctx, args[1:], stdout)
	case "search":
		return runSearchCmd(ctx, args[1:], stdout)
	case "history":
		return runHistoryCmd(ctx, args[1:], stdout)
	case "parse-flags":
		return runParseFlagsCmd(args[1:], stdout)
	case "templates":
		return runTemplatesCmd(args[1:], stdout)
	case "parse":
		return runParseCmd(args[1:], stdout)
	case "genmodel":
		return runGenModelCmd(args[1:], stdout)
	case "genparams":
		return runGenParamsCmd(args[1:], stdout)
	case "genflags":
		return runGenFlagsCmd(args[1:], stdout)
	case "stats":
		return runStatsCmd(args[1:], stdout)
	}
	return errors.New(usage)
}

// runTemplatesCmd implements the templates subcommand.
func runTemplatesCmd(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("templates", flag.ContinueOnError)
	in := fs.String("in", "tools/avlgen/wiki", "directory with the .wikitext files")
	out := fs.String("out", "", `file to write the JSON to ("-" for stdout); default <in>/templates.json`)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *out == "" {
		*out = filepath.Join(*in, "templates.json")
	}
	return runTemplates(*in, *out, stdout)
}

// runFetch implements the fetch subcommand.
func runFetch(ctx context.Context, args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("fetch", flag.ContinueOnError)
	out := fs.String("out", "tools/avlgen/wiki", "directory that receives the .wikitext files and manifest.json")
	api := fs.String("api", defaultAPI, "MediaWiki api.php URL")
	delay := fs.Duration("delay", time.Second, "pause between requests")
	retries := fs.Int("retries", 4, "extra attempts for a failed request")
	mode := fs.String("source", modeAuto, "where to download pages from: auto (raw wikitext, then rendered HTML), raw or view")
	dry := fs.Bool("dry-run", false, "print the API URLs that would be queried and exit")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *dry {
		return printDryRun(stdout, *api, *mode)
	}
	c := newClient(*api, *delay, *retries)
	return fetchAll(ctx, c, *out, *mode, time.Now, stdout)
}

// printDryRun lists the requests a fetch would make without sending any.
func printDryRun(w io.Writer, api, mode string) error {
	srcs, err := sources(mode)
	if err != nil {
		return err
	}
	site := siteRoot(api)
	const title = "<TITLE>"
	sayln(w, "list pages (repeated with &apcontinue=<token> until the reply has no continue):")
	sayln(w, "  "+listURL(api, ""))
	say(w, "then, for every title ending in %s, the first source that works (tried in this order, remembered once found):\n", pageSuffix)
	for _, s := range srcs {
		say(w, "  %-9s %s  -> %s\n", s.kind, s.url(site, title), s.format)
	}
	sayln(w, "and the revision id of each page (0 is recorded when this is refused):")
	sayln(w, "  "+infoURL(site, title))
	return nil
}
