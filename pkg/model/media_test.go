package model_test

import (
	"testing"

	"github.com/borud/xprinter/pkg/model"
)

func TestMediaTypeString(t *testing.T) {
	tests := map[model.MediaType]string{
		model.MediaGap:        "gap",
		model.MediaBlackMark:  "black-mark",
		model.MediaContinuous: "continuous",
	}

	for mt, want := range tests {
		if got := mt.String(); got != want {
			t.Errorf("MediaType(%d).String() = %q, want %q", int(mt), got, want)
		}
	}
}

func TestMediaTypeStringPanicsOnUnknown(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("String() on an unknown media type did not panic")
		}
	}()

	_ = model.MediaType(99).String()
}
