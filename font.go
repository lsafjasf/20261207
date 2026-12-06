package main

import "image"

// 5x7 bitmap glyphs for digits 0-9. '#' is ink.
var glyphs = [10][7]string{
	{".###.", "#...#", "#..##", "#.#.#", "##..#", "#...#", ".###."},
	{"..#..", ".##..", "..#..", "..#..", "..#..", "..#..", ".###."},
	{".###.", "#...#", "....#", "...#.", "..#..", ".#...", "#####"},
	{"#####", "...#.", "..#..", "...#.", "....#", "#...#", ".###."},
	{"...#.", "..##.", ".#.#.", "#..#.", "#####", "...#.", "...#."},
	{"#####", "#....", "####.", "....#", "....#", "#...#", ".###."},
	{".##..", ".#...", "#....", "####.", "#...#", "#...#", ".###."},
	{"#####", "....#", "...#.", "..#..", ".#...", ".#...", ".#..."},
	{".###.", "#...#", "#...#", ".###.", "#...#", "#...#", ".###."},
	{".###.", "#...#", "#...#", ".####", "....#", "...#.", ".##.."},
}

// renderGlyph draws digit d centered into a size x size gray tile.
// Background is bg, ink is ink. Used by the mock camera and by the
// recognizer to build templates.
func renderGlyph(d, size int, bg, ink uint8) *image.Gray {
	tile := image.NewGray(image.Rect(0, 0, size, size))
	for i := range tile.Pix {
		tile.Pix[i] = bg
	}
	g := glyphs[d%10]
	scale := size / 9
	if scale < 1 {
		scale = 1
	}
	w, h := 5*scale, 7*scale
	ox, oy := (size-w)/2, (size-h)/2
	for gy := 0; gy < 7; gy++ {
		for gx := 0; gx < 5; gx++ {
			if g[gy][gx] != '#' {
				continue
			}
			for dy := 0; dy < scale; dy++ {
				for dx := 0; dx < scale; dx++ {
					x, y := ox+gx*scale+dx, oy+gy*scale+dy
					if x >= 0 && x < size && y >= 0 && y < size {
						tile.SetGray(x, y, gray(ink))
					}
				}
			}
		}
	}
	return tile
}
