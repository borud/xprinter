package tspl_test

import (
	"testing"

	"github.com/borud/xprinter/pkg/tspl"
)

func TestPrimitives(t *testing.T) {
	tests := []struct {
		name string
		draw func(j *tspl.Job)
		want string
	}{
		{
			name: "text with default alignment omits the field",
			draw: func(j *tspl.Job) { j.Text(12, 10, tspl.Font16x24, tspl.Rotate0, 1, 1, tspl.AlignDefault, "TSPL OK") },
			want: `TEXT 12,10,"3",0,1,1,"TSPL OK"` + "\r\n",
		},
		{
			name: "text with alignment includes the field",
			draw: func(j *tspl.Job) { j.Text(0, 0, tspl.Font12x20, tspl.Rotate90, 2, 3, tspl.AlignCenter, "hi") },
			want: `TEXT 0,0,"2",90,2,3,2,"hi"` + "\r\n",
		},
		{
			name: "scalable font sizes in points",
			draw: func(j *tspl.Job) {
				j.Text(12, 180, tspl.FontScalable, tspl.Rotate0, 14, 14, tspl.AlignDefault, "Font0 14pt")
			},
			want: `TEXT 12,180,"0",0,14,14,"Font0 14pt"` + "\r\n",
		},
		{
			name: "text content is escaped",
			draw: func(j *tspl.Job) { j.Text(0, 0, tspl.Font8x12, tspl.Rotate0, 1, 1, tspl.AlignDefault, `a"b`) },
			want: `TEXT 0,0,"1",0,1,1,"a\["]b"` + "\r\n",
		},
		{
			name: "bar takes width and height",
			draw: func(j *tspl.Job) { j.Bar(12, 148, 376, 6) },
			want: "BAR 12,148,376,6\r\n",
		},
		{
			name: "box takes end coordinates",
			draw: func(j *tspl.Job) { j.Box(0, 0, 399, 319, 3) },
			want: "BOX 0,0,399,319,3\r\n",
		},
		{
			name: "barcode",
			draw: func(j *tspl.Job) { j.Barcode(10, 50, "128", 100, tspl.HRICenter, tspl.Rotate0, 2, 2, "ABC-123") },
			want: `BARCODE 10,50,"128",100,2,0,2,2,"ABC-123"` + "\r\n",
		},
		{
			name: "qrcode",
			draw: func(j *tspl.Job) { j.QRCode(12, 236, tspl.ECCMedium, 4, tspl.Rotate0, "XP420B") },
			want: `QRCODE 12,236,M,4,A,0,"XP420B"` + "\r\n",
		},
		{
			name: "erase",
			draw: func(j *tspl.Job) { j.Erase(150, 150, 200, 200) },
			want: "ERASE 150,150,200,200\r\n",
		},
		{
			name: "reverse",
			draw: func(j *tspl.Job) { j.Reverse(0, 0, 64, 32) },
			want: "REVERSE 0,0,64,32\r\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var j tspl.Job
			tt.draw(&j)

			if got := string(j.Bytes()); got != tt.want {
				t.Errorf("got  %q\nwant %q", got, tt.want)
			}
		})
	}
}
