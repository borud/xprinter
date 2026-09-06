// Package xprinter implements the xprinter command line interface.
package xprinter

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"github.com/borud/xprinter/pkg/transport"
	printer "github.com/borud/xprinter/pkg/xprinter"
)

// Options is the top level command line interface.
type Options struct {
	Target    string `kong:"help='printer target, eg usb:2d37:83d7 or /dev/usb/lp0. defaults to the first printer found',short='t'"`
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

// resolveTarget returns the explicit --target, or discovers one.
func (o *Options) resolveTarget(ctx context.Context) (string, error) {
	if o.Target != "" {
		return o.Target, nil
	}

	devices, err := transport.Discover(ctx)
	if err != nil {
		return "", fmt.Errorf("discover printers: %w", err)
	}
	if len(devices) == 0 {
		return "", fmt.Errorf("no printer found, and no --target given (transports: %v)", transport.Schemes())
	}

	return devices[0].Target, nil
}

// openPrinter connects to the selected printer.
func (o *Options) openPrinter(ctx context.Context) (*printer.Printer, error) {
	target, err := o.resolveTarget(ctx)
	if err != nil {
		return nil, err
	}

	return printer.Open(ctx, target, o.Logger())
}
