package tspl_test

import (
	"bytes"
	"image"
	"testing"

	"github.com/borud/xprinter/pkg/model"
	"github.com/borud/xprinter/pkg/raster"
	"github.com/borud/xprinter/pkg/tspl"
)

func loadedStock() model.Media {
	return model.Media{WidthMM: 50, HeightMM: 40, GapMM: 2, Type: model.MediaGap}
}

func TestNewJobHeader(t *testing.T) {
	j := tspl.NewJob(tspl.PageSetup{
		Media:   loadedStock(),
		Profile: model.XP420B,
		Density: 8,
		Speed:   4,
	})

	want := "SIZE 50 mm,40 mm\r\n" +
		"GAP 2 mm,0 mm\r\n" +
		"DIRECTION 0,0\r\n" +
		"REFERENCE 0,0\r\n" +
		"DENSITY 8\r\n" +
		"SPEED 4\r\n" +
		"CLS\r\n"

	if got := string(j.Bytes()); got != want {
		t.Errorf("header =\n%q\nwant\n%q", got, want)
	}
}

func TestNewJobOmitsUnsetDensityAndSpeed(t *testing.T) {
	j := tspl.NewJob(tspl.PageSetup{Media: loadedStock(), Profile: model.XP420B})

	if bytes.Contains(j.Bytes(), []byte("DENSITY")) {
		t.Error("emitted DENSITY for a zero value")
	}
	if bytes.Contains(j.Bytes(), []byte("SPEED")) {
		t.Error("emitted SPEED for a zero value")
	}
}

func TestNewJobClampsDensity(t *testing.T) {
	j := tspl.NewJob(tspl.PageSetup{Media: loadedStock(), Profile: model.XP420B, Density: 99})

	if !bytes.Contains(j.Bytes(), []byte("DENSITY 15\r\n")) {
		t.Errorf("density not clamped to 15: %q", j.Bytes())
	}
}

func TestNewJobMediaTypes(t *testing.T) {
	tests := []struct {
		name  string
		media model.Media
		want  string
	}{
		{
			name:  "gap",
			media: model.Media{WidthMM: 50, HeightMM: 40, GapMM: 2, GapOffsetMM: 0, Type: model.MediaGap},
			want:  "GAP 2 mm,0 mm\r\n",
		},
		{
			name:  "black mark",
			media: model.Media{WidthMM: 50, HeightMM: 40, GapMM: 3, Type: model.MediaBlackMark},
			want:  "BLINE 3 mm,0 mm\r\n",
		},
		{
			name:  "continuous",
			media: model.Media{WidthMM: 50, HeightMM: 40, Type: model.MediaContinuous},
			want:  "GAP 0 mm,0 mm\r\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			j := tspl.NewJob(tspl.PageSetup{Media: tt.media, Profile: model.XP420B})
			if !bytes.Contains(j.Bytes(), []byte(tt.want)) {
				t.Errorf("job does not contain %q:\n%q", tt.want, j.Bytes())
			}
		})
	}
}

func TestNewJobDirectionAndMirror(t *testing.T) {
	j := tspl.NewJob(tspl.PageSetup{
		Media:     loadedStock(),
		Profile:   model.XP420B,
		Direction: 1,
		Mirror:    true,
		Reference: image.Pt(10, 20),
	})

	if !bytes.Contains(j.Bytes(), []byte("DIRECTION 1,1\r\n")) {
		t.Errorf("direction/mirror wrong: %q", j.Bytes())
	}
	if !bytes.Contains(j.Bytes(), []byte("REFERENCE 10,20\r\n")) {
		t.Errorf("reference wrong: %q", j.Bytes())
	}
}

func TestFractionalMillimetres(t *testing.T) {
	j := tspl.NewJob(tspl.PageSetup{
		Media:   model.Media{WidthMM: 57.5, HeightMM: 31.75, GapMM: 2.5, Type: model.MediaGap},
		Profile: model.XP420B,
	})

	if !bytes.Contains(j.Bytes(), []byte("SIZE 57.5 mm,31.75 mm\r\n")) {
		t.Errorf("fractional size formatting wrong: %q", j.Bytes())
	}
}

// TestBitmapFraming pins the exact framing of the BITMAP command: header, then
// the raw payload with no separator, then CRLF. Getting this wrong desyncs the
// printer's parser for the rest of the job.
func TestBitmapFraming(t *testing.T) {
	b := raster.New(16, 2)
	b.Set(0, 0, true)

	var j tspl.Job
	j.Bitmap(200, 100, b, tspl.ModeOverwrite)

	want := append([]byte("BITMAP 200,100,2,2,0,"), b.Pix...)
	want = append(want, '\r', '\n')

	if got := j.Bytes(); !bytes.Equal(got, want) {
		t.Errorf("bitmap framing =\n% #02x\nwant\n% #02x", got, want)
	}
}

// TestBitmapPayloadSurvivesCRLF checks that a payload containing 0x0d 0x0a is
// written verbatim rather than being treated as a line ending.
func TestBitmapPayloadSurvivesCRLF(t *testing.T) {
	b := raster.New(16, 1)
	b.Pix[0] = 0x0d
	b.Pix[1] = 0x0a

	var j tspl.Job
	j.Bitmap(0, 0, b, tspl.ModeOverwrite)

	want := []byte("BITMAP 0,0,2,1,0,\x0d\x0a\x0d\x0a")
	if got := j.Bytes(); !bytes.Equal(got, want) {
		t.Errorf("payload = % #02x, want % #02x", got, want)
	}
}

func TestPrint(t *testing.T) {
	var j tspl.Job
	j.Print(1, 2)

	if got := string(j.Bytes()); got != "PRINT 1,2\r\n" {
		t.Errorf("Print() = %q, want %q", got, "PRINT 1,2\r\n")
	}
}

func TestLen(t *testing.T) {
	var j tspl.Job
	j.Command("CLS")

	if j.Len() != len("CLS\r\n") {
		t.Errorf("Len() = %d, want %d", j.Len(), len("CLS\r\n"))
	}
}
