package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	controls "github.com/egoist/mygo/ui/mobile"
)

type palette struct{ name, bg, card, accent, secondary string }

var palettes = []palette{
	{"Midnight Violet", "#100F1A", "#201F30", "#B6A4FF", "#FFB990"},
	{"Mint", "#0B1218", "#192731", "#60EBC7", "#8BDAFA"},
	{"Ocean Blue", "#07121F", "#112639", "#68BDFF", "#76F3EB"},
	{"Sunset Amber", "#1B110E", "#32211A", "#FFB655", "#FF907B"},
	{"Crimson Red", "#190C12", "#301920", "#FF7086", "#FFB8A5"},
	{"Monochrome", "#151515", "#292929", "#EEEEEE", "#C0C0C0"},
	{"AMOLED Black", "#000000", "#121212", "#FFFFFF", "#B4B4BF"},
}

func paletteIndex(name string) int {
	for i, p := range palettes {
		if p.name == name {
			return i
		}
	}
	return 0
}

var secondaryAccent s.Color

// The Android window owns the single UI theme. Rebuild styled nodes on selection.
func applyPalette(p palette) {
	bg, card, accent := s.Hex(p.bg), s.Hex(p.card), s.Hex(p.accent)
	secondaryAccent = s.Hex(p.secondary)
	mColorBg, mColorCard, mColorAccent = bg, card, accent
	mColorText, mColorTextMuted = s.Hex("#F5F5FA"), card.Mix(s.Hex("#FFFFFF"), .72)
	mColorCardSubtle, mColorInputBg = bg.Mix(card, .4), bg
	mColorCardBorder, mColorDivider = card.Mix(accent, .08), card.Mix(accent, .2)
	mColorInputBorder, mColorSecBorder = card.Mix(accent, .45), card.Mix(accent, .22)
	mColorSecBg, mColorSecHover, mColorSecPress = card.Mix(accent, .08), card.Mix(accent, .17), card.Mix(accent, .25)
	mColorAccentHover, mColorAccentPress = accent.Mix(mColorText, .15), accent.Mix(bg, .15)
	mColorAccentText = s.Hex("#101014")
	mColorAccentTint, mColorAccentLine = accent.Alpha(.14), accent.Alpha(.42)
	mColorInfoBg, mColorInfoBorder, mColorInfoText = accent.Alpha(.06), accent.Alpha(.18), accent
}

func (m *mobile) paletteSheet() {
	controls.Sheet(m.picker, controls.SheetOptions{Label: "Palet warna", Background: mColorCard, Detents: []float32{.8, .95}}, func() {
		ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1)).Children(func() {
			m.palettePicker()
			ui.Button("Selesai").Style(mPrimaryBtn()).OnClick(func() { m.picker.Set(false) })
		})
	})
}
func (m *mobile) palettePicker() {
	mCard(func() {
		ui.Text("Palet warna").Style(s.FontSize(17), s.FontWeight(s.Semibold))
		for i, p := range palettes {
			selected := i == m.palette.Peek()
			bg := mColorCardSubtle
			if selected {
				bg = mColorAccentTint
			}
			ui.Row().Style(s.Width(s.Fill), s.Height(50), s.PaddingX(12), s.Align(s.Center), s.Gap(10), s.Radius(14), s.Background(bg)).OnClick(func() { m.palette.Set(i) }).Children(func() {
				ui.Row().Style(s.Gap(2)).Children(func() {
					for _, c := range []string{p.bg, p.card, p.accent, p.secondary} {
						ui.Box().Style(s.Width(11), s.Height(24), s.Radius(4), s.Background(s.Hex(c)))
					}
				})
				ui.Text(p.name).Style(s.Grow(1), s.FontSize(14), s.FontWeight(s.Medium))
				if selected {
					ui.Icon(mIconCheck).Style(s.Width(20), s.Height(20), s.TextColor(mColorAccent))
				}
			})
		}
	})
}
