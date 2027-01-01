package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type confirmModal struct {
	open    *ui.Signal[bool]
	title   *ui.Signal[string]
	body    *ui.Signal[string]
	label   *ui.Signal[string]
	danger  *ui.Signal[bool]
	onAgree func()
}

func newConfirmModal() *confirmModal {
	return &confirmModal{
		open:   ui.NewSignal(false),
		title:  ui.NewSignal(""),
		body:   ui.NewSignal(""),
		label:  ui.NewSignal("Ya"),
		danger: ui.NewSignal(true),
	}
}

func (c *confirmModal) ask(title, body, label string, danger bool, fn func()) {
	c.title.Set(title)
	c.body.Set(body)
	c.label.Set(label)
	c.danger.Set(danger)
	c.onAgree = fn
	c.open.Set(true)
}

func (c *confirmModal) Dialogs() {
	ui.Dialog(c.open, func(panel ui.Element) {
		panel.Style(
			s.Padding(22),
			s.Gap(14),
			s.Radius(12),
			s.Background(colorCardSolid),
			s.BorderWidth(1),
			s.BorderColor(colorCardBorder),
			s.MaxWidth(420),
		)
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
			ui.Show(c.danger, func() {
				ui.Box().Style(
					s.Width(38),
					s.Height(38),
					s.Radius(10),
					s.Background(colorDangerBg),
					s.BorderWidth(1),
					s.BorderColor(colorDangerBorder),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Shrink(0),
				).Children(func() {
					ui.Icon(iconWarning).Style(s.Width(18), s.Height(18), s.TextColor(colorDangerText))
				})
			}, func() {
				ui.Box().Style(
					s.Width(38),
					s.Height(38),
					s.Radius(10),
					s.Background(colorWarnBg),
					s.BorderWidth(1),
					s.BorderColor(colorWarnBorder),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Shrink(0),
				).Children(func() {
					ui.Icon(iconWarning).Style(s.Width(18), s.Height(18), s.TextColor(colorWarnText))
				})
			})
			ui.Text(func() string { return c.title.Get() }).Style(s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(colorText), s.Grow(1), s.Shrink(1))
		})
		ui.Text(func() string { return c.body.Get() }).Style(s.FontSize(13), s.TextColor(colorTextMuted), s.Width(s.Fill))
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).Children(func() {
			ui.Button("Batal").Style(secondaryBtnStyle()).OnClick(func() {
				c.open.Set(false)
				c.onAgree = nil
			})
			ui.Show(c.danger, func() {
				ui.Button(func() string { return c.label.Get() }).Style(dangerBtnStyle()).OnClick(func() {
					fn := c.onAgree
					c.open.Set(false)
					c.onAgree = nil
					if fn != nil {
						fn()
					}
				})
			}, func() {
				ui.Button(func() string { return c.label.Get() }).Style(primaryBtnStyle()).OnClick(func() {
					fn := c.onAgree
					c.open.Set(false)
					c.onAgree = nil
					if fn != nil {
						fn()
					}
				})
			})
		})
	})
}
