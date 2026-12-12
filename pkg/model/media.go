// Package model holds the value types shared across xprinter: the label media
// loaded in a printer and the fixed profile of each printer model.
//
// These types are a public contract. Other programs, such as the labeler
// label designer, use them directly, so changes must stay compatible.
package model

import "fmt"

// MediaType describes how the printer finds the boundary between labels.
type MediaType int

// Media types.
const (
	// MediaGap is die-cut stock with a translucent gap between labels.
	MediaGap MediaType = iota

	// MediaBlackMark is stock carrying a printed black registration mark.
	MediaBlackMark

	// MediaContinuous is unsegmented stock with no boundary to detect.
	MediaContinuous
)

// String returns the lower-case name of the media type. It panics on an
// unknown type.
func (t MediaType) String() string {
	switch t {
	case MediaGap:
		return "gap"
	case MediaBlackMark:
		return "black-mark"
	case MediaContinuous:
		return "continuous"
	default:
		panic(fmt.Sprintf("unexpected media type: %d", int(t)))
	}
}

// Media describes the label stock loaded in the printer, in millimetres, which
// is how stock is sold and what TSPL accepts.
//
// WidthMM and HeightMM are the size of one label. GapMM is the length of the
// gap or black mark between labels, and GapOffsetMM is its offset, the second
// argument to TSPL's GAP and BLINE commands. Both are ignored for continuous
// media.
type Media struct {
	WidthMM     float64
	HeightMM    float64
	GapMM       float64
	GapOffsetMM float64
	Type        MediaType
}
