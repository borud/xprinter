package xprinter

import (
	"context"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"strings"

	"github.com/borud/xprinter/pkg/model"
	"github.com/borud/xprinter/pkg/raster"
	"github.com/borud/xprinter/pkg/tspl"
	"golang.org/x/image/font/sfnt"
)

type printCmd struct {
	Text []string `kong:"arg,optional,help='text to print. read from stdin when omitted'"`

	Width     float64 `kong:"help='label width in mm',default='50'"`
	Height    float64 `kong:"help='label height in mm',default='40'"`
	Gap       float64 `kong:"help='gap between labels in mm. zero means continuous media',default='2'"`
	BlackMark bool    `kong:"help='media carries black registration marks instead of gaps'"`
	Margin    float64 `kong:"help='margin around the text in mm',default='2'"`

	Align  string  `kong:"help='horizontal text alignment',default='center',enum='left,center,right'"`
	VAlign string  `kong:"help='vertical text alignment',default='middle',enum='top,middle,bottom'"`
	Font   string  `kong:"help='path to a TTF or OTF font. defaults to the embedded Go font',type='existingfile'"`
	Bold   bool    `kong:"help='use the embedded bold font'"`
	Mono   bool    `kong:"help='use the embedded monospace font'"`
	MinPt  float64 `kong:"help='smallest point size to consider',default='4'"`
	MaxPt  float64 `kong:"help='largest point size to consider',default='96'"`

	Density int `kong:"help='print darkness, 0 to 15',default='8'"`
	Speed   int `kong:"help='print speed in inches per second',default='4'"`
	Copies  int `kong:"help='number of copies',default='1'"`

	Output  string `kong:"help='write the TSPL job to this file instead of printing',short='o'"`
	Preview string `kong:"help='write a PNG preview of the label to this file'"`
	Force   bool   `kong:"help='print even if the printer reports a fault'"`
}

func (c *printCmd) Run(opt *Options) error {
	ctx := context.Background()

	text, err := c.content()
	if err != nil {
		return err
	}

	b, err := c.render(model.XP420B, text)
	if err != nil {
		return err
	}

	if c.Preview != "" {
		if err := writePreview(c.Preview, b); err != nil {
			return err
		}
	}

	job := c.job(b)

	if c.Output != "" {
		// #nosec G306 -- a TSPL job is not secret and is meant to be inspected
		// and piped around.
		if err := os.WriteFile(c.Output, job.Bytes(), 0o644); err != nil {
			return fmt.Errorf("write job to %q: %w", c.Output, err)
		}
		fmt.Printf("wrote %d bytes to %s\n", job.Len(), c.Output)

		return nil
	}

	return c.send(ctx, opt, job)
}

// content returns the text to print, from the arguments or from stdin.
func (c *printCmd) content() (string, error) {
	if len(c.Text) > 0 {
		return strings.Join(c.Text, " "), nil
	}

	b, err := io.ReadAll(os.Stdin)
	if err != nil {
		return "", fmt.Errorf("read text from stdin: %w", err)
	}

	text := strings.TrimRight(string(b), "\r\n")
	if strings.TrimSpace(text) == "" {
		return "", fmt.Errorf("no text given; pass it as arguments or on stdin")
	}

	return text, nil
}

// media builds the stock description from the flags.
func (c *printCmd) media() model.Media {
	m := model.Media{
		WidthMM:  c.Width,
		HeightMM: c.Height,
		GapMM:    c.Gap,
		Type:     model.MediaGap,
	}

	switch {
	case c.BlackMark:
		m.Type = model.MediaBlackMark
	case c.Gap == 0:
		m.Type = model.MediaContinuous
	}

	return m
}

// font resolves the typeface from the flags.
func (c *printCmd) font() (*sfnt.Font, error) {
	if c.Font != "" {
		// #nosec G304 -- the font path comes from the user running the command.
		data, err := os.ReadFile(c.Font)
		if err != nil {
			return nil, fmt.Errorf("read font %q: %w", c.Font, err)
		}

		return raster.ParseFont(data)
	}

	switch {
	case c.Bold:
		return raster.BoldFont(), nil
	case c.Mono:
		return raster.MonoFont(), nil
	default:
		return raster.DefaultFont(), nil
	}
}

func (c *printCmd) verticalAlignment() raster.VAlign {
	switch c.VAlign {
	case "top":
		return raster.VAlignTop
	case "middle":
		return raster.VAlignMiddle
	case "bottom":
		return raster.VAlignBottom
	default:
		panic(fmt.Sprintf("unexpected vertical alignment: %q", c.VAlign))
	}
}

func (c *printCmd) alignment() raster.Align {
	switch c.Align {
	case "left":
		return raster.AlignLeft
	case "center":
		return raster.AlignCenter
	case "right":
		return raster.AlignRight
	default:
		panic(fmt.Sprintf("unexpected alignment: %q", c.Align))
	}
}

// render lays text out on a label-sized bitmap.
func (c *printCmd) render(profile model.Profile, text string) (*raster.Bitmap, error) {
	face, err := c.font()
	if err != nil {
		return nil, err
	}

	stock := c.media()

	// The head can be narrower than the media. Laying out to the full label
	// width would silently lose whatever falls past the head's last dot.
	labelWidth, height := profile.LabelDots(stock)
	width := profile.PrintableWidthDots(stock)
	if width <= 0 || height <= 0 {
		return nil, fmt.Errorf("label size %g x %g mm is empty", c.Width, c.Height)
	}
	if width < labelWidth {
		fmt.Fprintf(os.Stderr, "note: %g mm media is wider than the %d mm print head; using the leftmost %d dots\n",
			c.Width, profile.HeadWidthDots/profile.DotsPerMM, width)
	}

	margin := profile.Dots(c.Margin)
	area := image.Rect(margin, margin, width-margin, height-margin)
	if area.Dx() <= 0 || area.Dy() <= 0 {
		return nil, fmt.Errorf("margin of %g mm leaves no room on a %g x %g mm label",
			c.Margin, c.Width, c.Height)
	}

	b := raster.New(width, height)

	pt, err := raster.FitText(b, area, text, raster.TextStyle{
		Font:   face,
		MinPt:  c.MinPt,
		MaxPt:  c.MaxPt,
		Align:  c.alignment(),
		VAlign: c.verticalAlignment(),
		DPI:    float64(profile.DPI()),
	})
	if err != nil {
		return nil, fmt.Errorf("lay out text: %w", err)
	}
	fmt.Fprintf(os.Stderr, "fitted text at %.2fpt on a %dx%d dot label\n", pt, width, height)

	return b, nil
}

// job wraps the rendered bitmap in a complete TSPL job.
func (c *printCmd) job(b *raster.Bitmap) *tspl.Job {
	j := tspl.NewJob(tspl.PageSetup{
		Media:   c.media(),
		Profile: model.XP420B,
		Density: c.Density,
		Speed:   c.Speed,
	})
	j.Bitmap(0, 0, b, tspl.ModeOverwrite)
	j.Print(1, c.Copies)

	return j
}

// send transmits the job, refusing to print into a reported fault.
func (c *printCmd) send(ctx context.Context, opt *Options, job *tspl.Job) error {
	p, err := opt.openPrinter(ctx)
	if err != nil {
		return err
	}
	defer p.Close()

	// A write-only transport cannot answer, so a status failure is not fatal.
	status, err := p.Status(ctx)
	switch {
	case err != nil:
		opt.Logger().Debug("could not read status before printing", "err", err)
	case !status.OK() && !c.Force:
		return fmt.Errorf("printer reports a fault (%s); use --force to print anyway", status)
	}

	if err := p.Send(ctx, job); err != nil {
		return fmt.Errorf("send job: %w", err)
	}
	fmt.Printf("sent %d bytes\n", job.Len())

	return nil
}

func writePreview(path string, b *raster.Bitmap) error {
	// #nosec G304 -- the preview path comes from the user running the command.
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create preview %q: %w", path, err)
	}
	defer f.Close()

	if err := png.Encode(f, b.ToImage()); err != nil {
		return fmt.Errorf("encode preview: %w", err)
	}

	return nil
}
