// Command xprinter drives Xprinter thermal label printers over TSPL. It lists
// attached printers, prints text labels, calibrates media and reports status.
// Run "xprinter --help" for the commands.
package main

import (
	"fmt"
	"os"

	"github.com/alecthomas/kong"
	"github.com/borud/xprinter/pkg/cli/xprinter"
)

var opt xprinter.Options

func main() {
	ktx := kong.Parse(&opt,
		kong.Description("drive Xprinter thermal label printers over TSPL"),
		kong.UsageOnError(),
		kong.ConfigureHelp(kong.HelpOptions{
			Compact:             true,
			NoExpandSubcommands: true,
		}),
	)

	if err := ktx.Run(&opt); err != nil {
		fmt.Printf("\nError: %v\n\n", err)
		os.Exit(1)
	}
}
