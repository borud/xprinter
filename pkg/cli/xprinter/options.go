// Package xprinter implements the xprinter command line interface.
package xprinter

import (
	"context"
	"log/slog"
	"os"
	"strings"

	printer "github.com/borud/xprinter/pkg/xprinter"
)

// Options is the top level command line interface.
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

// Logger returns the logger configured by the global flags. Library code takes
// a logger explicitly, so this is the one place the CLI decides what that is.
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

// openPrinter connects to the printer named by --target.
//
// The flag accepts an id, serial number, model name or transport target, and
// is resolved through Find so that a partial serial is enough. A bare
// transport target that matches no discovered device is passed through
// unchanged, which is what makes tcp:// and file:// targets work.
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
