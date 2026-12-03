// This file intentionally has NO build constraint: it is pure data/math (the
// font gamma-correction parameters the Direct3D 11 renderer uploads in the
// frame constant buffer), so it compiles - and its unit test runs - on every
// platform, like d3d11_slots.go.
package windows

import "github.com/FlameInTheDark/go-gpui/platform/internal/fontparams"

// gammaCorrectionRatios computes the gamma correction ratios (adapted
// from microsoft/terminal's dwrite.cpp); see fontparams.Ratios.
func gammaCorrectionRatios(gamma float32) [4]float32 {
	return fontparams.Ratios(gamma)
}

// gammaRenderingParameters carries the font rendering parameters uploaded in
// the frame constant buffer (RenderingParameters + GammaParams).
type gammaRenderingParameters struct {
	gammaRatios       [4]float32
	grayscaleContrast float32
	subpixelContrast  float32
}

// newGammaRenderingParameters resolves the parameters from the environment,
// defaulting to gamma 1.8, grayscale contrast 1.0 and subpixel contrast 0.5.
func newGammaRenderingParameters() gammaRenderingParameters {
	p := fontparams.FromEnv()
	return gammaRenderingParameters{
		gammaRatios:       p.Ratios,
		grayscaleContrast: p.GrayscaleContrast,
		subpixelContrast:  p.SubpixelContrast,
	}
}
