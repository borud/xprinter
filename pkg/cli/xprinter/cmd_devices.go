package xprinter

import (
	"context"
	"fmt"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/borud/xprinter/pkg/transport"
	printer "github.com/borud/xprinter/pkg/xprinter"
)

type devicesCmd struct {
	Long bool `kong:"help='show everything known about each printer',short='l'"`
}

func (c *devicesCmd) Run(_ *Options) error {
	devices, err := printer.Discover(context.Background())
	if err != nil {
		return err
	}
	if len(devices) == 0 {
		return fmt.Errorf("no printers found (transports in this build: %v)", transport.Schemes())
	}

	if c.Long {
		c.printLong(devices)

		return nil
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	defer w.Flush()

	fmt.Fprintln(w, "ID\tMODEL\tTRANSPORT\tTARGET")
	for _, d := range devices {
		id := d.ID
		if !d.Stable {
			id += " (unstable)"
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", id, d.Model, d.Transport, d.Target)
	}

	return nil
}

func (c *devicesCmd) printLong(devices []printer.Device) {
	for i, d := range devices {
		if i > 0 {
			fmt.Println()
		}

		fmt.Printf("%s\n", d)
		field("id", d.ID)
		if !d.Stable {
			field("id stability", "unstable - this printer reports no serial number")
		}
		field("target", d.Target)
		field("transport", d.Transport)
		field("manufacturer", d.Manufacturer)
		field("model", d.Model)
		field("serial", d.Serial)
		if d.VendorID != 0 || d.ProductID != 0 {
			field("usb ids", fmt.Sprintf("%04x:%04x", d.VendorID, d.ProductID))
		}
		if len(d.Commands) > 0 {
			field("advertised", strings.Join(d.Commands, ", "))
		}
		field("ieee 1284", d.DeviceIDString)
		field("profile", fmt.Sprintf("%s, %d dots/mm, head %d dots",
			d.Profile.Name, d.Profile.DotsPerMM, d.Profile.HeadWidthDots))
		if !d.Recognised {
			field("profile match", "model not recognised; using a default for this family")
		}
	}
}

func field(name, value string) {
	if value == "" {
		return
	}
	fmt.Printf("  %-14s %s\n", name, value)
}
