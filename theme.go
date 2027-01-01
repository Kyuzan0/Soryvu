package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"soryvu/assets"
)

// WinUI 3 Fluent Dark palette harmonized with Soryvu's mint accent.
var (
	colorWinBg        = s.Hex("#10161A")
	colorCardSolid    = s.Hex("#192329")
	colorCardMica     = s.RGBA(26, 37, 44, 0.82)
	colorCardBorder   = s.Hex("#2A3A43")
	colorCardSubtle   = s.Hex("#131C21")
	colorSidebarSolid = s.Hex("#121A1F")
	colorDivider      = s.Hex("#26353D")

	colorInputBg     = s.Hex("#11191E")
	colorInputBorder = s.Hex("#384B55")

	colorAccent      = s.Hex("#53D9B0")
	colorAccentHover = s.Hex("#6FE5C2")
	colorAccentPress = s.Hex("#42C49D")
	colorAccentText  = s.Hex("#0B241E")
	colorAccentTint  = s.RGBA(83, 217, 176, 0.12)
	colorAccentLine  = s.RGBA(83, 217, 176, 0.42)

	colorText        = s.Hex("#EDF5F4")
	colorTextMuted   = s.Hex("#9EB3BC")
	colorTextCaption = s.Hex("#8299A4")

	colorSecBg     = s.Hex("#23313A")
	colorSecHover  = s.Hex("#2C3E49")
	colorSecPress  = s.Hex("#1C2830")
	colorSecBorder = s.Hex("#3A4F5A")

	colorDangerBg     = s.Hex("#3B1E24")
	colorDangerHover  = s.Hex("#4A252D")
	colorDangerPress  = s.Hex("#30181D")
	colorDangerBorder = s.Hex("#7D3A46")
	colorDangerText   = s.Hex("#FFB8C1")

	colorWarnBg     = s.RGBA(245, 185, 66, 0.12)
	colorWarnBorder = s.RGBA(245, 185, 66, 0.42)
	colorWarnText   = s.Hex("#F7CE76")

	colorInfoBg     = s.RGBA(96, 195, 252, 0.11)
	colorInfoBorder = s.RGBA(96, 195, 252, 0.36)
	colorInfoText   = s.Hex("#8ED7FF")
)

var (
	iconModeLAN     = assets.Icon("lan")
	iconModeSpeaker = assets.Icon("speaker")
	iconPair        = assets.Icon("speaker-pair")
	iconPC          = assets.Icon("pc-audio")
	iconMic         = assets.Icon("microphone")
	iconWave        = assets.Icon("waveform")
	iconVolume      = assets.Icon("volume")
	iconRadio       = assets.Icon("radio")
	iconGear        = assets.Icon("gear")
	iconShield      = assets.Icon("shield")
	iconCopy        = assets.Icon("copy")
	iconInfo        = assets.Icon("info")
	iconCheck       = assets.Icon("check")
	iconWarning     = assets.Icon("warning")
	iconCross       = assets.Icon("cross")
)

func soryvuTheme() *ui.Theme {
	t := ui.DarkTheme().WithAccent(colorAccent)
	t.Background = colorWinBg
	t.Surface = colorSecBg
	t.SurfaceHover = colorSecHover
	t.SurfacePressed = colorSecPress
	t.Border = colorSecBorder
	t.Text = colorText
	t.TextMuted = colorTextMuted
	t.AccentText = colorAccentText
	return t
}

func cardBackground() s.Color {
	if ui.Current().Vibrancy().Get() {
		return colorCardMica
	}
	return colorCardSolid
}

func primaryBtnStyle() s.Attr {
	return s.Of(
		s.Background(colorAccent),
		s.TextColor(colorAccentText),
		s.FontWeight(s.Semibold),
		s.FontSize(13),
		s.Height(34),
		s.PaddingX(14),
		s.Radius(5),
		s.Hover(s.Background(colorAccentHover)),
		s.Pressed(s.Background(colorAccentPress)),
		s.Disabled(s.Background(colorCardSubtle), s.TextColor(colorTextCaption), s.BorderWidth(1), s.BorderColor(colorDivider)),
	)
}

func secondaryBtnStyle() s.Attr {
	return s.Of(
		s.Background(colorSecBg),
		s.TextColor(colorText),
		s.BorderWidth(1),
		s.BorderColor(colorSecBorder),
		s.FontSize(13),
		s.Height(34),
		s.PaddingX(14),
		s.Radius(5),
		s.Hover(s.Background(colorSecHover)),
		s.Pressed(s.Background(colorSecPress)),
		s.Disabled(s.Background(colorCardSubtle), s.TextColor(colorTextCaption), s.BorderColor(colorDivider)),
	)
}

func dangerBtnStyle() s.Attr {
	return s.Of(
		s.Background(colorDangerBg),
		s.TextColor(colorDangerText),
		s.BorderWidth(1),
		s.BorderColor(colorDangerBorder),
		s.FontSize(13),
		s.Height(34),
		s.PaddingX(14),
		s.Radius(5),
		s.Hover(s.Background(colorDangerHover)),
		s.Pressed(s.Background(colorDangerPress)),
		s.Disabled(s.Background(colorCardSubtle), s.TextColor(colorTextCaption), s.BorderColor(colorDivider)),
	)
}

// formatMS avoids IEEE 754 signed-zero output ("-0.0 ms").
func formatMS(v float64) string {
	if v > -0.05 && v < 0.05 {
		v = 0
	}
	if v >= 0 {
		return "+" + formatFloat1(v) + " ms"
	}
	return formatFloat1(v) + " ms"
}

func formatFloat1(v float64) string {
	neg := v < 0
	if neg {
		v = -v
	}
	tenths := int64(v*10 + 0.5)
	whole := tenths / 10
	frac := tenths % 10
	if neg && (whole > 0 || frac > 0) {
		return "-" + itoa64(whole) + "." + itoa64(frac)
	}
	return itoa64(whole) + "." + itoa64(frac)
}

func itoa64(n int64) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

func inputStyle() s.Attr {
	return s.Of(
		s.Background(colorInputBg),
		s.TextColor(colorText),
		s.BorderWidth(1),
		s.BorderColor(colorInputBorder),
		s.Radius(5),
		s.Height(34),
		s.PaddingX(10),
		s.FontSize(13),
		s.FocusWithin(s.BorderColor(colorAccent)),
	)
}

func card(fn func()) ui.Element {
	return ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(16),
		s.Gap(10),
		s.Background(cardBackground()),
		s.BorderWidth(1),
		s.BorderColor(colorCardBorder),
		s.Radius(8),
	).Children(fn)
}

func accentCard(fn func()) ui.Element {
	return ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(14),
		s.Gap(8),
		s.Background(colorAccentTint),
		s.BorderWidth(1),
		s.BorderColor(colorAccentLine),
		s.Radius(8),
	).Children(fn)
}

func sectionLabel(title string) {
	ui.Text(title).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(colorTextMuted), s.LetterSpacing(0.4))
}

func pageHeader(icon *ui.SVG, title, subtitle string, right func()) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12), s.PaddingBottom(4)).Children(func() {
		ui.Box().Style(
			s.Width(38),
			s.Height(38),
			s.Radius(8),
			s.Background(colorAccentTint),
			s.BorderWidth(1),
			s.BorderColor(colorAccentLine),
			s.Align(s.Center),
			s.Justify(s.Center),
		).Children(func() {
			ui.Icon(icon).Style(s.Width(20), s.Height(20), s.TextColor(colorAccent))
		})
		ui.Column().Style(s.Gap(2), s.Grow(1), s.Shrink(1)).Children(func() {
			ui.Text(title).Style(s.FontSize(22), s.FontWeight(s.Semibold), s.TextColor(colorText))
			ui.Text(subtitle).Style(s.FontSize(12), s.TextColor(colorTextMuted))
		})
		if right != nil {
			right()
		}
	})
}

func settingsRow(title, desc string, right func()) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(16)).Children(func() {
		ui.Column().Style(s.Gap(2), s.Grow(1), s.Shrink(1)).Children(func() {
			ui.Text(title).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(colorText))
			if desc != "" {
				ui.Text(desc).Style(s.FontSize(12), s.TextColor(colorTextMuted))
			}
		})
		if right != nil {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(right)
		}
	})
}

func sliderRow(label string, sig *ui.Signal[float64], minVal, maxVal float64, readout func() string) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
		ui.Text(label).Style(s.Width(132), s.FontSize(13), s.TextColor(colorText))
		ui.Slider(sig, minVal, maxVal).Style(s.Grow(1), s.MinWidth(140))
		ui.Text(readout).Style(s.Width(58), s.TextAlign(s.End), s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(colorAccent), s.FontFeatures("tnum"))
	})
}

func dividerLine() {
	ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(colorDivider))
}

func infoBar(kind, text *ui.Signal[string]) {
	ui.DynamicOn(func() string { return kind.Get() }, func(k string) {
		bg, border, fg, ic := colorInfoBg, colorInfoBorder, colorInfoText, iconInfo
		switch k {
		case "success":
			bg, border, fg, ic = colorAccentTint, colorAccentLine, colorAccent, iconCheck
		case "warning":
			bg, border, fg, ic = colorWarnBg, colorWarnBorder, colorWarnText, iconWarning
		case "error":
			bg, border, fg, ic = colorDangerBg, colorDangerBorder, colorDangerText, iconCross
		}
		ui.Row().Style(
			s.Width(s.Fill),
			s.PaddingX(12),
			s.PaddingY(9),
			s.Gap(10),
			s.Align(s.Center),
			s.Background(bg),
			s.BorderWidth(1),
			s.BorderColor(border),
			s.Radius(6),
		).Children(func() {
			ui.Icon(ic).Style(s.Width(15), s.Height(15), s.TextColor(fg), s.Shrink(0))
			ui.Text(func() string { return text.Get() }).Style(s.FontSize(12), s.TextColor(colorText), s.Grow(1), s.Shrink(1))
		})
	})
}
