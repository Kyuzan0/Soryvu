package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
)

// gallery embeds the source paths so the preview works offline and on GitHub.
func gallery() {
	files, err := filepath.Glob("assets/icons/*.svg")
	if err != nil || len(files) == 0 {
		log.Fatal("cannot list assets/icons")
	}
	var b strings.Builder
	height := 164 + 104*((len(files)+5)/6)
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="960" height="%d" viewBox="0 0 960 %d" font-family="Segoe UI, sans-serif">
<rect width="100%%" height="100%%" rx="22" fill="#0b141a"/>
<text x="36" y="60" fill="#f2fbff" font-size="34" font-weight="700">Soryvu</text>
<text x="38" y="92" fill="#80a7b4" font-size="15">Ikon antarmuka  /  24 × 24  /  2 px</text>
<text x="920" y="61" text-anchor="end" font-size="16" fill="#73eac7">%d SVG</text>
`, height, height, len(files))
	for i, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			log.Fatal(err)
		}
		name := strings.TrimSuffix(filepath.Base(file), ".svg")
		src := strings.Replace(string(data), "currentColor", "#73eac7", -1)
		src = strings.Replace(src, "<svg ", `<svg x="52" y="17" width="34" height="34" `, 1)
		fmt.Fprintf(&b, `<g transform="translate(%d %d)"><rect width="138" height="94" rx="12" fill="#14232b"/>%s<text x="69" y="76" font-size="13" text-anchor="middle" fill="#dcebf0">%s</text></g>
`, 36+i%6*150, 124+i/6*104, strings.TrimSpace(src), name)
	}
	b.WriteString("</svg>\n")
	if err := os.WriteFile("assets/images/icons.svg", []byte(b.String()), 0644); err != nil {
		log.Fatal(err)
	}
}
