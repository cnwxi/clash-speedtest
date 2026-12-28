package main

import (
	"image/color"
	"math"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
)

func TestDisabledLogColourHasReadableContrast(t *testing.T) {
	desktop := desktopTheme{}
	for _, variant := range []fyne.ThemeVariant{theme.VariantLight, theme.VariantDark} {
		foreground := desktop.Color(theme.ColorNameDisabled, variant)
		background := desktop.Color(theme.ColorNameInputBackground, variant)
		ratio := contrastRatio(foreground, background)
		if ratio < 4.5 {
			t.Errorf("variant %v disabled text contrast = %.2f:1, want at least 4.5:1", variant, ratio)
		}
	}
}

func contrastRatio(first, second color.Color) float64 {
	firstLuminance := relativeLuminance(first)
	secondLuminance := relativeLuminance(second)
	darker := math.Min(firstLuminance, secondLuminance)
	lighter := math.Max(firstLuminance, secondLuminance)
	return (lighter + 0.05) / (darker + 0.05)
}

func relativeLuminance(value color.Color) float64 {
	red, green, blue, _ := value.RGBA()
	return 0.2126*linearChannel(red) + 0.7152*linearChannel(green) + 0.0722*linearChannel(blue)
}

func linearChannel(value uint32) float64 {
	channel := float64(value) / 65535
	if channel <= 0.04045 {
		return channel / 12.92
	}
	return math.Pow((channel+0.055)/1.055, 2.4)
}
