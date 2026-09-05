// Package model holds the shared value types used across the xprinter library.
// These types are part of the public contract: the label designer in ../tspl
// consumes them directly, so keep the surface small and additions deliberate.
package model

import "fmt"

// MediaType describes how the printer finds the boundary between labels.
type MediaType int

const (
	// MediaGap is die-cut stock, labels separated by a translucent gap.
	MediaGap MediaType = iota

	// MediaBlackMark is stock carrying a printed black registration mark.
	MediaBlackMark

	// MediaContinuous is unsegmented stock with no boundary to detect.
	MediaContinuous
)

// String returns the lower-case name of the media type.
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

// Media describes the label stock loaded in the printer. Measurements are in
// millimetres, which is both how stock is sold and what TSPL SIZE and GAP
// accept directly.
type Media struct {
	WidthMM     float64
	HeightMM    float64
	GapMM       float64
	GapOffsetMM float64
	Type        MediaType
}
