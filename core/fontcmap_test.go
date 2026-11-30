package core

import (
	"errors"
	"testing"
)

func TestFontErrorIdentityParents(t *testing.T) {
	t.Parallel()
	if !errors.Is(ErrFontCmapUnsupported, ErrFontContract) || !errors.Is(ErrFontContract, ErrPrimitiveContract) {
		t.Fatal("unsupported cmap must be a font contract error, and that a Primitive contract error")
	}
	if errors.Is(ErrFontContract, ErrFontCmapUnsupported) || errors.Is(ErrJSONContract, ErrFontContract) {
		t.Fatal("font errors match the wrong direction or a foreign contract")
	}
}
