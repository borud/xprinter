package xprinter

import (
	"fmt"

	"github.com/borud/xprinter/pkg/appinfo"
)

type versionCmd struct{}

func (c *versionCmd) Run(_ *Options) error {
	fmt.Println(appinfo.String())

	return nil
}
