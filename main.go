// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

// SuperSubtitler-v2 makes subtitles for videos: it listens to every audio
// track, writes down what is said with whisper.cpp (on the processor or a
// graphics card), and puts the subtitles next to the video and into a copy
// of it. Started without files it opens its web page (127.0.0.1 only);
// with files it works on them in the terminal.
//
// Where things are (template go-cli of dev-starterkit):
//
//	main.go      start, flags, commands, exit codes; the only place that calls os.Exit
//	work.go      the command line run over files
//	serve.go     the web page: server, API, jobs queue, watched folder
//	install.go   install and uninstall (start menu entry)
//	errors.go    UserError: what the user sees, what only goes to the log
//	output.go    console output: [OK] [INFO] [WARN] [ERROR]
//	logging.go   log file with rotation
//	paths.go     where settings, log and downloads live
//	config.go    settings file (INI): defaults, checks, missing keys
//	files.go     atomic writes, backups
//	console_*.go Windows console: colours, window stays open on double-click
//	internal/runtime   engine, FFmpeg and models: pinned, mirrored, downloaded
//	internal/media     FFmpeg: what a file holds, its sound, the new video
//	internal/engine    ssv2-engine: language and transcription
//	internal/subtitle  readable subtitles from the engine's words
//	internal/job       the work for one file
//	internal/web       the page itself (HTML, CSS, JS)
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
)

// version is set by the release build with
//
//	go build -ldflags "-X main.version=1.2.3"
//
// Local builds say "dev". Never edit it by hand: the tag is the only source.
var version = "dev"

const (
	appName = "SuperSubtitler-v2" // shown to users, file names on Windows
	appID   = "supersubtitler-v2" // lower case: Linux paths, log file name
)

// Exit codes. They are part of the interface: scripts rely on them, the help
// text and the README list them. Program specific codes start at 10.
const (
	exitOK        = 0 // everything done
	exitError     = 1 // at least one thing failed; the message says what to do
	exitUsage     = 2 // wrong call: unknown flag, missing argument
	exitCancelled = 3 // stopped by the user (Ctrl+C); nothing half done was left
)

func main() {
	code := run(os.Args[1:], os.Stdout, os.Stderr)
	// Started by double-click or drag and drop, the console window would
	// close at once and take every message with it. The wait ends by itself
	// after a minute, so a scheduled task that starts the program the same
	// way never hangs.
	if launchedByDoubleClick() && !noWait && !quitByPage.Load() {
		waitForEnter(os.Stdin, os.Stdout, time.Minute)
	}
	os.Exit(code)
}

// afterUpdate is the process of the version before, when this one was
// started by the update (selfupdate.go); serve waits for it to end.
var afterUpdate int

// noWait is -nowait: set by run, read by main.
var noWait bool

// quitByPage: Quit on the web page ended the program, nothing to read.
var quitByPage atomic.Bool

type options struct {
	command     string // "", serve, setup, install, uninstall, link
	showVersion bool
	debug       bool
	files       []string
	lang        string
	translate   bool
	to          *string // -to: languages to translate into; nil the setting
	fromSub     string  // -fromsub: subtitle track number or .srt file
	music       bool    // -music: hear everything, sung text too
	tracks      []int
	channel     int
	model       string
	container   string
	srtOnly     bool
	outDir      string
	force       bool
	cpu         bool
	noBrowser   bool
}

// run is main without os.Exit: deferred cleanup always runs, and tests can
// call it with their own arguments and writers.
func run(args []string, stdout, stderr io.Writer) (code int) {
	out := newOutput(stdout, stderr)
	logger := slog.New(slog.DiscardHandler)
	// First defer: a panic anywhere below ends here, with a message instead
	// of a stack trace and an exit code instead of a crash.
	defer catchCrash(out, &logger, &code)

	if pid, ok := afterUpdatePID(args); ok {
		afterUpdate = pid
	}
	args = slices.DeleteFunc(slices.Clone(args), func(a string) bool { return strings.HasPrefix(a, afterUpdateFlag) })
	opts, err := parseFlags(args, stderr)
	if errors.Is(err, flag.ErrHelp) {
		return exitOK
	}
	if err != nil {
		return finish(out, logger, "", err)
	}
	if opts.showVersion {
		fmt.Fprintf(stdout, "%s %s\n", appName, version)
		return exitOK
	}

	paths, err := defaultPaths()
	if err != nil {
		return finish(out, logger, "", err)
	}
	level := slog.LevelInfo
	if opts.debug {
		level = slog.LevelDebug
	}
	l, closeLog, err := openLog(paths.LogFile, level)
	if err != nil {
		// Without a log the tool still works; the user hears about it once.
		out.Warn("No log file (" + err.Error() + "). The program continues without one.")
	} else {
		logger = l
		defer closeLog()
	}
	logger.Info("start", "version", version, "args", args)

	loaded, err := loadConfig(paths.ConfigFile)
	if err != nil {
		return finish(out, logger, paths.LogFile, err)
	}
	reportConfig(out, logger, paths.ConfigFile, loaded)
	cfg := withFlags(loaded.Config, opts)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	switch opts.command {
	case "install":
		err = install(out, logger, paths)
	case "uninstall":
		err = uninstall(out, logger, paths)
	case "setup":
		err = setupRuntime(ctx, cfg, paths, out, logger)
	case "serve":
		err = serve(ctx, cfg, paths, out, logger, !opts.noBrowser && cfg.OpenBrowser)
		if err == nil {
			noWait = true // ended on the page (Quit): its window closes too
		}
	case "link":
		err = showLink(out, paths)
	default:
		err = work(ctx, cfg, paths, opts, out, logger)
	}
	return finish(out, logger, paths.LogFile, err)
}

// colonFlags turns SuperSubtitler's "-lang:de" into "-lang=de", so the
// spellings of the first SuperSubtitler keep working.
func colonFlags(args []string) []string {
	out := make([]string, len(args))
	for i, a := range args {
		if strings.HasPrefix(a, "-") && !strings.Contains(a, "=") {
			if k, v, ok := strings.Cut(a, ":"); ok && len(k) > 1 && !strings.ContainsAny(k, `/\`) {
				a = k + "=" + v
			}
		}
		out[i] = a
	}
	return out
}

func parseFlags(args []string, stderr io.Writer) (options, error) {
	opts := options{channel: -1}
	if len(args) > 0 {
		switch args[0] {
		case "serve", "setup", "install", "uninstall", "link":
			opts.command, args = args[0], args[1:]
		}
	}
	fs := flag.NewFlagSet(appName, flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.BoolVar(&opts.showVersion, "version", false, "print the version and exit")
	fs.BoolVar(&opts.debug, "debug", false, "write more details to the log file")
	fs.StringVar(&opts.lang, "lang", "", "the spoken language, e.g. -lang de (skips the detection)")
	fs.BoolVar(&opts.translate, "translate", false, "subtitles in English, whatever the language spoken")
	fs.BoolVar(&opts.music, "music", false, "music or a concert: the silence filter is off for these files, so sung text is heard too")
	fs.StringVar(&opts.fromSub, "fromsub", "", "translate these subtitles instead of hearing the sound: a subtitle track (-fromsub 2) or an .srt file; needs -to")
	to := fs.String("to", "-", "also subtitles in these languages, e.g. -to de or -to de,fr (translated; default from the settings, -to none for none)")
	trackList := fs.String("track", "", "audio track(s) to subtitle, e.g. -track 2 or -track 1,3 (default: the best of every language)")
	fs.IntVar(&opts.channel, "channel", -1, "listen only to this physical channel of the track (0 = first)")
	fs.StringVar(&opts.model, "model", "", "speech model: fast, balanced or best (default from the settings)")
	mp4 := fs.Bool("mp4", false, "write an MP4 instead of an MKV")
	mkv := fs.Bool("mkv", false, "write an MKV (overrides container=mp4 of the settings)")
	fs.BoolVar(&opts.srtOnly, "srtonly", false, "write only the .srt files, no video")
	fs.StringVar(&opts.outDir, "out", "", "folder for the results (default: next to the video)")
	fs.BoolVar(&opts.force, "force", false, "do files again that have subtitles already")
	fs.BoolVar(&opts.cpu, "cpu", false, "use the processor only, no graphics card")
	fs.BoolVar(&noWait, "nowait", false, "do not wait for Enter at the end (scripts, shortcuts)")
	fs.BoolVar(&opts.noBrowser, "nobrowser", false, "serve: do not open the browser")
	auto := fs.Bool("auto", true, "never ask (always on; kept for SuperSubtitler's scripts)")
	fs.Usage = func() {
		fmt.Fprintf(stderr, "%s %s\n\nUsage:\n  %s [flags] FILE|FOLDER...   subtitles for these files\n  %s [serve]                   the web page (127.0.0.1)\n  %s setup                     download engine, FFmpeg and models now\n  %s install | uninstall       start menu entry\n  %s link                      the address of the running page, for another browser\n\nFlags:\n",
			appName, version, appID, appID, appID, appID, appID)
		fs.PrintDefaults()
		fmt.Fprint(stderr, "\nExit codes:\n  0 everything done\n  1 something failed (the message says what to do)\n  2 wrong call\n  3 stopped by the user\n")
	}
	if err := fs.Parse(colonFlags(args)); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return opts, err
		}
		// The flag package has already printed the problem and the usage.
		return opts, usageError("")
	}
	_ = auto // ignore: -auto of SuperSubtitler is always on here
	if *to != "-" {
		v := *to
		if strings.EqualFold(v, "none") {
			v = ""
		}
		codes, err := parseLanguages(v)
		if err != nil {
			return opts, usageError("-to: " + err.Error())
		}
		opts.to = &codes
	}
	opts.files = fs.Args()
	if *mp4 && *mkv {
		return opts, usageError("-mp4 and -mkv together: choose one")
	}
	if *mp4 {
		opts.container = "mp4"
	} else if *mkv {
		opts.container = "mkv"
	}
	if *trackList != "" {
		for _, p := range strings.Split(*trackList, ",") {
			n, err := strconv.Atoi(strings.TrimSpace(p))
			if err != nil || n < 1 {
				return opts, usageError("-track takes track numbers from 1, e.g. -track 2 or -track 1,3")
			}
			opts.tracks = append(opts.tracks, n-1)
		}
	}
	if opts.model != "" && !strings.ContainsAny(opts.model, `/\`) {
		switch opts.model {
		case "fast", "balanced", "best":
		default:
			return opts, usageError("-model takes fast, balanced or best")
		}
	}
	if opts.command == "" && len(opts.files) == 0 && !opts.showVersion {
		opts.command = "serve"
	}
	if opts.command != "" && len(opts.files) > 0 {
		return opts, usageError(opts.command + " takes no files")
	}
	return opts, nil
}

// withFlags lays the flags of this run over the settings.
func withFlags(c config, o options) config {
	if o.model != "" {
		c.Model = o.model
	}
	if o.container != "" {
		c.Container = o.container
	}
	if o.srtOnly {
		c.SRTOnly = true
	}
	if o.outDir != "" {
		c.OutputFolder = o.outDir
	}
	if o.cpu {
		c.GPU = false
	}
	return c
}

func reportConfig(out *output, logger *slog.Logger, path string, l configLoad) {
	if l.Created {
		out.Info("Settings file created with default values: " + path)
		logger.Info("config created", "path", path)
	}
	switch {
	case len(l.Added) > 3:
		out.Info(fmt.Sprintf("%d new settings added to %s (a copy of the old file is next to it, ending in .bak)", len(l.Added), path))
	case len(l.Added) > 0:
		out.Info("New setting added to " + path + ": " + strings.Join(l.Added, ", ") + " (a copy of the old file is next to it, ending in .bak)")
	}
	for _, key := range l.Added {
		logger.Info("config key added", "key", key)
	}
	for _, w := range l.Warnings {
		out.Warn(w)
		logger.Warn("config", "problem", w)
	}
}
