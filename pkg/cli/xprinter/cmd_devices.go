package xprinter

import (
	"context"
	"fmt"
	"os"
	"text/tabwriter"

	"github.com/borud/xprinter/pkg/transport"
)

type devicesCmd struct{}

func (c *devicesCmd) Run(_ *Options) error {
	devices, err := transport.Discover(context.Background())
	if err != nil {
		return fmt.Errorf("discover printers: %w", err)
	}
	if len(devices) == 0 {
		return fmt.Errorf("no printers found (transports in this build: %v)", transport.Schemes())
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	defer w.Flush()

	fmt.Fprintln(w, "TARGET\tVENDOR\tPRODUCT\tSERIAL")
	for _, d := range devices {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", d.Target, d.Vendor, d.Product, d.Serial)
	}

	return nil
}
