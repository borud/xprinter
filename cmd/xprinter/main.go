// Command xprinter drives Xprinter label printers over TSPL.
//
// This is a placeholder entry point; the kong-based CLI arrives with step 11 of
// plan/plan.md.
package main

import (
	"fmt"

	"github.com/borud/xprinter/pkg/appinfo"
)

func main() {
	fmt.Println(appinfo.String())
}
