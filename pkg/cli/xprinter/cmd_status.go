package xprinter

import (
	"context"
	"fmt"
)

type statusCmd struct{}

func (c *statusCmd) Run(opt *Options) error {
	ctx := context.Background()

	p, err := opt.openPrinter(ctx)
	if err != nil {
		return err
	}
	defer p.Close()

	s, err := p.Status(ctx)
	if err != nil {
		return fmt.Errorf("query status: %w", err)
	}

	fmt.Printf("state:   %s\n", s.State)
	fmt.Printf("warning: %s\n", s.Warning)
	fmt.Printf("fault:   %s\n", s.Fault)
	fmt.Printf("media:   %s\n", s.MediaFault)
	fmt.Printf("ready:   %v\n", s.Ready())

	return nil
}
