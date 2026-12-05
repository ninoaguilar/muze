package main

import (
	"github.com/charmbracelet/x/ansi"
	"strings"
)

var typographyFold = strings.NewReplacer("’", "'", "‘", "'", "–", "-", "—", "-")

func wrapTitle(value string, width int) []string {
	words := strings.Fields(value)
	if len(words) == 0 {
		return []string{value}
	}
	lines := []string{}
	current := ""
	for _, word := range words {
		candidate := word
		if current != "" {
			candidate = current + " " + word
		}
		if ansi.StringWidth(candidate) > width && current != "" {
			lines = append(lines, current)
			current = word
		} else {
			current = candidate
		}
	}
	if current != "" {
		lines = append(lines, current)
	}
	if len(lines) > 2 {
		lines[1] = clip(strings.Join(lines[1:], " "), width)
		lines = lines[:2]
	}
	for i := range lines {
		lines[i] = clip(lines[i], width)
	}
	return lines
}

var displayGlyphs = map[rune][5]string{
	' ':  {"   ", "   ", "   ", "   ", "   "},
	'A':  {" █ ", "█ █", "███", "█ █", "█ █"},
	'B':  {"██ ", "█ █", "██ ", "█ █", "██ "},
	'C':  {" ██", "█  ", "█  ", "█  ", " ██"},
	'D':  {"██ ", "█ █", "█ █", "█ █", "██ "},
	'E':  {"███", "█  ", "██ ", "█  ", "███"},
	'F':  {"███", "█  ", "██ ", "█  ", "█  "},
	'G':  {" ██", "█  ", "█ █", "█ █", " ██"},
	'H':  {"█ █", "█ █", "███", "█ █", "█ █"},
	'I':  {"███", " █ ", " █ ", " █ ", "███"},
	'J':  {"███", "  █", "  █", "█ █", " █ "},
	'K':  {"█ █", "█ █", "██ ", "█ █", "█ █"},
	'L':  {"█  ", "█  ", "█  ", "█  ", "███"},
	'M':  {"█ █", "███", "███", "█ █", "█ █"},
	'N':  {"█ █", "███", "███", "███", "█ █"},
	'Ñ':  {" ▀ ", "█ █", "███", "███", "█ █"},
	'Á':  {" ▀ ", " █ ", "█ █", "███", "█ █"},
	'É':  {" ▀ ", "███", "██ ", "█  ", "███"},
	'Í':  {" ▀ ", "███", " █ ", " █ ", "███"},
	'Ó':  {" ▀ ", " █ ", "█ █", "█ █", " █ "},
	'Ú':  {" ▀ ", "█ █", "█ █", "█ █", "███"},
	'Ü':  {"▀ ▀", "█ █", "█ █", "█ █", "███"},
	'O':  {" █ ", "█ █", "█ █", "█ █", " █ "},
	'P':  {"██ ", "█ █", "██ ", "█  ", "█  "},
	'Q':  {" █ ", "█ █", "█ █", " ██", "  █"},
	'R':  {"██ ", "█ █", "██ ", "█ █", "█ █"},
	'S':  {" ██", "█  ", " █ ", "  █", "██ "},
	'T':  {"███", " █ ", " █ ", " █ ", " █ "},
	'U':  {"█ █", "█ █", "█ █", "█ █", "███"},
	'V':  {"█ █", "█ █", "█ █", "█ █", " █ "},
	'W':  {"█ █", "█ █", "███", "███", "█ █"},
	'X':  {"█ █", "█ █", " █ ", "█ █", "█ █"},
	'Y':  {"█ █", "█ █", " █ ", " █ ", " █ "},
	'Z':  {"███", "  █", " █ ", "█  ", "███"},
	'0':  {"███", "█ █", "█ █", "█ █", "███"},
	'1':  {" █ ", "██ ", " █ ", " █ ", "███"},
	'2':  {"██ ", "  █", " █ ", "█  ", "███"},
	'3':  {"██ ", "  █", "██ ", "  █", "██ "},
	'4':  {"█ █", "█ █", "███", "  █", "  █"},
	'5':  {"███", "█  ", "██ ", "  █", "██ "},
	'6':  {" ██", "█  ", "██ ", "█ █", "██ "},
	'7':  {"███", "  █", " █ ", " █ ", " █ "},
	'8':  {"██ ", "█ █", "██ ", "█ █", "██ "},
	'9':  {"██ ", "█ █", " ██", "  █", "██ "},
	'-':  {"   ", "   ", "███", "   ", "   "},
	'\'': {" █ ", " █ ", "   ", "   ", "   "},
}

func displayTitle(value string, width int) []string {
	letters := []rune(strings.ToUpper(typographyFold.Replace(value)))
	if len(letters) == 0 || len(letters) > 24 {
		return nil
	}
	gap := 1
	if len(letters)*4-1 > width {
		gap = 0
	}
	if len(letters)*3+gap*(len(letters)-1) > width {
		return nil
	}
	rows := make([]string, 5)
	for index, letter := range letters {
		glyph, ok := displayGlyphs[letter]
		if !ok {
			return nil
		}
		for row := range rows {
			if index > 0 {
				rows[row] += strings.Repeat(" ", gap)
			}
			rows[row] += glyph[row]
		}
	}
	if len(letters) < 12 && ansi.StringWidth(rows[0])*2 < width {
		for row := range rows {
			rows[row] = doubled(rows[row])
		}
	}
	return rows
}
func doubled(value string) string {
	var out strings.Builder
	for _, r := range value {
		out.WriteRune(r)
		out.WriteRune(r)
	}
	return out.String()
}
func displayHeadline(value string, width int) ([]string, string) {
	words := strings.Fields(value)
	for count := len(words); count > 0; count-- {
		if title := displayTitle(strings.Join(words[:count], " "), width); title != nil {
			return title, strings.Join(words[count:], " ")
		}
	}
	return nil, ""
}
