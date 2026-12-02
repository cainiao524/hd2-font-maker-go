package mygoapp

import (
	"slices"
	"strings"
	"unicode"
)

var westernPreviewLines = []string{
	"For Super Earth!", "Pour la Super-Terre !", "Für Über-Erde!", "Per la Super Terra!",
	"¡Por la Supertierra!", "Pela Superterra!", "Za Super Ziemię!",
}

const russianUpper = "АБВГДЕЁЖЗИЙКЛМНОПРСТУФХЦЧШЩЪЫЬЭЮЯ"

// Keep the former catalog sample at the front (including its locale's first
// line). Extended specimens are shared so changing UI language never loses a script.
func fullPreviewSample(base string) string {
	lines := strings.Split(base, "\n")
	for _, line := range append(slices.Clone(westernPreviewLines), "За Супер-Землю!") {
		if !slices.Contains(lines, line) {
			lines = append(lines, line)
		}
	}
	lines = append(lines, russianUpper, strings.ToLower(russianUpper), "ABCDEFGHIJKLMNOPQRSTUVWXYZ", "abcdefghijklmnopqrstuvwxyz", "0123456789", "!\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~")
	for _, span := range [][2]rune{{0x00a1, 0x00ff}, {0x0100, 0x017f}, {0x0180, 0x024f}, {0x1e00, 0x1eff}} {
		var part []rune
		for cp := span[0]; cp <= span[1]; cp++ {
			if cp == 0x00ad || unicode.IsControl(cp) {
				continue
			} // invisible soft hyphen
			part = append(part, cp)
			if len(part) == 20 {
				lines = append(lines, string(part))
				part = nil
			}
		}
		if len(part) > 0 {
			lines = append(lines, string(part))
		}
	}
	return strings.Join(append(lines, "€₽₤₣₧₿™№‰‱†‡•…", "‘’‚‛“”„‟«»‹›‐‑‒–—―−", "←↑→↓↔×÷±°ºª"), "\n")
}

// The old renderer stopped after 512 runes or the bottom of a fixed bitmap.
// Keep each display page short; split long unbroken user text on rune boundaries.
// The editable text itself is never shortened or rewrapped in settings.
func samplePages(text string) []string {
	var lines []string
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		r := []rune(line)
		for len(r) > 24 {
			lines = append(lines, string(r[:24]))
			r = r[24:]
		}
		lines = append(lines, string(r))
	}
	var pages []string
	for len(lines) > 0 {
		n := min(5, len(lines))
		pages = append(pages, strings.Join(lines[:n], "\n"))
		lines = lines[n:]
	}
	return pages
}
