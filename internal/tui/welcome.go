package tui

import (
	"strings"

	"charm.land/lipgloss/v2"
)

// logo is assets/icon.svg in half blocks: y and the stem of k (Y), then the arms of k and the cursor (C)
var logo = []string{
	"..........YY......",
	"..........YY......",
	"YY....YY..YY...CC.",
	"YY....YY..YY..CC..",
	".YY..YY...YY.CC...",
	"..YYYY....YYCC....",
	"...YY.....YY.CC...",
	"..YY......YY..CC..",
	"..YY......YY...CC.",
	".YY...............",
	".YY.......CCCCCCC.",
	"..................",
}

// drawLogo is the logo as terminal rows, two of its lines to a row
func drawLogo() []string {
	var rows []string
	for at := 0; at+1 < len(logo); at += 2 {
		var out strings.Builder
		for i := range logo[at] {
			upper, lower := logo[at][i], logo[at+1][i]
			cell, half := upper, "█"
			switch {
			case upper == '.' && lower == '.':
				out.WriteString(" ")
				continue
			case lower == '.':
				half = "▀"
			case upper == '.':
				cell, half = lower, "▄"
			}
			ink := styleKey
			if cell == 'C' {
				ink = styleCode
			}
			out.WriteString(ink.Render(half))
		}
		rows = append(rows, out.String())
	}
	return rows
}

// welcomeKeys are the ways in worth knowing before the first ask
var welcomeKeys = [][2]string{
	{"/sessions", "go on with, or read, a saved conversation"},
	{"/settings", "the server, the model, limits and themes"},
	{"/jobs start", "run a long command beside the session"},
	{"@path", "show the model a picture"},
	{"f1", "every key"},
}

// welcome fills a session nothing was said in; nil when the terminal has no room for it
func (m *model) welcome() []string {
	s := m.status()
	model := styleAccent.Render("ykode") + styleDim.Render(" · ") + styleBold.Render(s.model)
	if s.ctxSize > 0 {
		model += styleDim.Render(" · " + tokCount(s.ctxSize) + " window")
	}
	rows := []string{model, styleDim.Render(screenRow(shortenHome(s.root), rootRoom)), ""}
	column := 0
	for _, k := range welcomeKeys {
		column = max(column, lipgloss.Width(k[0]))
	}
	for _, k := range welcomeKeys {
		rows = append(rows, styleKey.Render(padTo(k[0], column))+"  "+styleDim.Render(k[1]))
	}
	if mark := drawLogo(); len(mark)+1+len(rows) <= m.view.height { // a short terminal keeps the words
		rows = append(append(mark, ""), rows...)
	}
	wide := 0
	for _, row := range rows {
		wide = max(wide, lipgloss.Width(row))
	}
	if len(rows) > m.view.height || wide > m.width {
		return nil
	}
	out := make([]string, m.view.height)
	above, left := (m.view.height-len(rows))/2, strings.Repeat(" ", (m.width-wide)/2)
	for i, row := range rows {
		out[above+i] = left + row
	}
	return out
}
