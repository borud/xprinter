// Package xprinter is the command line interface of the xprinter command,
// built with kong. Options is the root: it holds the global flags and one
// field per subcommand, and each subcommand's Run method receives it.
package xprinter

import (
	"context"
	"log/slog"
	"os"
	"strings"

	printer "github.com/borud/xprinter/pkg/xprinter"
)

// Options is the root of the command line, to be parsed with kong.Parse.
type Options struct {
	Target    string `kong:"help='which printer: an id, serial, model name or transport target. defaults to the only one found',short='t'"`
	LogLevel  string `kong:"help='log level',default='warn',enum='debug,info,warn,error'"`
	LogFormat string `kong:"help='log output format',default='text',enum='text,json'"`

	Devices   devicesCmd   `kong:"cmd,aliases='ls',help='list attached printers'"`
	Print     printCmd     `kong:"cmd,help='print a text label'"`
	Calibrate calibrateCmd `kong:"cmd,help='make the printer measure the loaded media'"`
	Settings  settingsCmd  `kong:"cmd,help='print the stored configuration on a label'"`
	Status    statusCmd    `kong:"cmd,help='query printer status'"`
	Version   versionCmd   `kong:"cmd,help='show build version'"`
}

// Logger returns a logger writing to stderr with the level and format chosen
// by --log-level and --log-format.
func (o *Options) Logger() *slog.Logger {
	level := slog.LevelWarn
	switch o.LogLevel {
	case "debug":
		level = slog.LevelDebug
	case "info":
		level = slog.LevelInfo
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	}

	opts := &slog.HandlerOptions{Level: level}

	if o.LogFormat == "json" {
		return slog.New(slog.NewJSONHandler(os.Stderr, opts))
	}

	return slog.New(slog.NewTextHandler(os.Stderr, opts))
}

// openPrinter connects to the printer named by --target, matching it against
// discovered devices so that a partial serial is enough. A target containing
// a colon that matches no device is opened directly, which is how tcp:// and
// file:// targets work.
func (o *Options) openPrinter(ctx context.Context) (*printer.Printer, error) {
	device, err := printer.Find(ctx, o.Target)
	if err == nil {
		return device.Open(ctx, o.Logger())
	}

	if o.Target == "" || !strings.Contains(o.Target, ":") {
		return nil, err
	}

	return printer.Open(ctx, o.Target, o.Logger())
}
