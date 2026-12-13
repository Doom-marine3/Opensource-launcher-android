package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type Port struct {
	ID, Name, Tag, Color string
	Exes                 []string // prefixos aceitos do executável
	Hint                 string   // o que colocar na pasta do jogo
}

var ports = []Port{
	{"ecwolf", "ECWolf", "EC", "#a01818", []string{"ecwolf"}, "arquivos do Wolfenstein 3D (VSWAP.WL6 e os outros) ou Spear of Destiny"},
	{"uzdoom", "UZDoom", "UZ", "#2b6ea8", []string{"uzdoom"}, "doom.wad, doom2.wad, freedoom2.wad, heretic.wad, hexen.wad..."},
	{"psydoom", "PsyDoom", "PD", "#9c2a1a", []string{"psydoom"}, "o arquivo .cue do disco de PlayStation do Doom ou Final Doom, com os .bin"},
	{"doom64", "Doom64EX+", "64", "#8a3b12", []string{"doom64ex"}, "DOOM64.WAD"},
	{"eduke32", "EDuke32", "DN", "#b8860b", []string{"eduke32"}, "DUKE3D.GRP"},
	{"raze", "Raze", "SW", "#0d6b6b", []string{"raze"}, "SW.GRP do Shadow Warrior (e TD.GRP ou WT.GRP, se tiver as expansões)"},
	{"nblood", "NBlood", "NB", "#6d0f0f", []string{"nblood"}, "BLOOD.RFF e os demais arquivos do Blood"},
	{"quake1", "DarkPlaces", "Q1", "#6b4a2b", []string{"darkplaces"}, "a pasta id1 com pak0.pak (e pak1.pak)"},
	{"quake2", "Yamagi Quake II", "Q2", "#3f6b3a", []string{"yquake2", "quake2"}, "a pasta baseq2 com pak0.pak"},
	{"xash3d", "Xash3D FWGS", "X3", "#d97b00", []string{"xash3d"}, "a pasta valve do Half-Life"},
	{"sam", "Serious Sam Classic", "SS", "#c06000", []string{"serioussam", "serioussam_"}, "a instalação do jogo (o .exe fica na pasta Bin dele)"},
	{"quake3", "ioquake3", "Q3", "#b02a10", []string{"ioquake3"}, "a pasta baseq3 com pak0.pk3 (e os pak1 a pak8, se tiver)"},
	{"rtcw", "iortcw", "RW", "#5a5a5a", []string{"iowolfsp"}, "a pasta main com pak0.pk3"},
	{"dhewm3", "dhewm3", "D3", "#7a2a6a", []string{"dhewm3"}, "a pasta base com pak000.pk4"},
}

type Item struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Size int64  `json:"size"`
}

func walk(root string, depth int, visit func(path string, e fs.DirEntry)) {
	root = filepath.Clean(root)
	filepath.WalkDir(root, func(p string, e fs.DirEntry, err error) error {
		if err != nil || p == root {
			return nil
		}
		visit(p, e)
		if e.IsDir() {
			rel, _ := filepath.Rel(root, p)
			if strings.Count(rel, string(filepath.Separator)) >= depth {
				return filepath.SkipDir
			}
		}
		return nil
	})
}

func item(name, path string) Item {
	i := Item{Name: name, Path: path}
	if s, err := os.Stat(path); err == nil && !s.IsDir() {
		i.Size = s.Size()
	}
	return i
}

func sorted(a []Item) []Item {
	sort.Slice(a, func(i, j int) bool { return strings.ToLower(a[i].Name) < strings.ToLower(a[j].Name) })
	return a
}

func findExe(p Port, dir string) string {
	var found []string
	walk(dir, 2, func(path string, e fs.DirEntry) {
		n := strings.ToLower(e.Name())
		if e.IsDir() || filepath.Ext(n) != ".exe" || strings.Contains(n, "ded") {
			return
		}
		for _, pre := range p.Exes {
			if strings.HasPrefix(n, pre) {
				found = append(found, path)
				return
			}
		}
	})
	if len(found) == 0 {
		return ""
	}
	sort.Strings(found)
	return found[len(found)-1]
}

var iwads = map[string]bool{"doom.wad": true, "doom1.wad": true, "doom2.wad": true, "tnt.wad": true, "plutonia.wad": true, "heretic.wad": true, "hexen.wad": true, "freedoom1.wad": true, "freedoom2.wad": true, "freedm.wad": true, "chex.wad": true, "strife1.wad": true}

// jogos do Shadow Warrior que o Raze abre; o -iwad aceita o arquivo de cada um
var razeGames = map[string]string{"sw.grp": "Shadow Warrior", "td.grp": "Twin Dragon", "wt.grp": "Wanton Destruction"}

var xashNames = map[string]string{"valve": "Half-Life", "gearbox": "Opposing Force", "bshift": "Blue Shift", "cstrike": "Counter-Strike"}

// pastas principais dos jogos que usam pak/pk3/pk4
var mainPak = map[string]struct{ dir, file string }{
	"quake1": {"id1", "pak0.pak"},
	"quake2": {"baseq2", "pak0.pak"},
	"quake3": {"baseq3", "pak0.pk3"},
	"rtcw":   {"main", "pak0.pk3"},
	"dhewm3": {"base", "pak000.pk4"},
}

func findGames(id, dir string) []Item {
	out := []Item{}
	walk(dir, 3, func(path string, e fs.DirEntry) {
		if e.IsDir() {
			return
		}
		n := strings.ToLower(e.Name())
		parent := strings.ToLower(filepath.Base(filepath.Dir(path)))
		ok := false
		switch id {
		case "uzdoom":
			ok = iwads[n] || filepath.Ext(n) == ".ipk3"
		case "doom64":
			ok = n == "doom64.wad"
		case "ecwolf":
			switch n {
			case "vswap.wl6", "vswap.wl1", "vswap.sod", "vswap.sdm", "vswap.n3d":
				ok = true
			}
		case "nblood":
			ok = n == "blood.rff"
		case "eduke32":
			ok = filepath.Ext(n) == ".grp"
		case "raze":
			_, ok = razeGames[n]
		case "psydoom":
			ok = filepath.Ext(n) == ".cue"
		case "xash3d":
			ok = n == "liblist.gam" || n == "gameinfo.txt"
		case "sam":
			ok = strings.HasPrefix(n, "serioussam") && filepath.Ext(n) == ".exe"
		default:
			m := mainPak[id]
			ok = n == m.file && parent == m.dir
		}
		if ok {
			name := e.Name()
			if _, paks := mainPak[id]; paks {
				name = filepath.Base(filepath.Dir(filepath.Dir(path))) + " (" + parent + ")"
			}
			if id == "raze" {
				name = razeGames[n] + " (" + e.Name() + ")"
			}
			if id == "xash3d" {
				folder := filepath.Dir(path)
				name = filepath.Base(folder)
				if t, known := xashNames[strings.ToLower(name)]; known {
					name = t + " (" + name + ")"
				}
				// uma entrada por pasta, mesmo com liblist.gam e gameinfo.txt
				for _, g := range out {
					if filepath.Dir(g.Path) == folder {
						return
					}
				}
				i := item(name, path)
				if s, err := os.Stat(filepath.Join(folder, "pak0.pak")); err == nil {
					i.Size = s.Size()
				}
				out = append(out, i)
				return
			}
			if id == "sam" {
				name = filepath.Base(filepath.Dir(filepath.Dir(path))) + " - " + name
			}
			out = append(out, item(name, path))
		}
	})
	return sorted(out)
}

// findMods: arquivos avulsos ou, nos jogos id Tech e Serious Sam, pastas de mod.
func findMods(id, dir, game string) []Item {
	out := []Item{}
	if m, ok := mainPak[id]; ok {
		if game == "" {
			return out
		}
		root := filepath.Dir(filepath.Dir(game))
		entries, _ := os.ReadDir(root)
		for _, e := range entries {
			if e.IsDir() && !strings.EqualFold(e.Name(), m.dir) && hasData(filepath.Join(root, e.Name())) {
				out = append(out, item(e.Name(), filepath.Join(root, e.Name())))
			}
		}
		return sorted(out)
	}
	if id == "psydoom" { // cada mod é uma pasta com arquivos que substituem os do disco
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			if e.IsDir() {
				out = append(out, item(e.Name(), filepath.Join(dir, e.Name())))
			}
		}
		return sorted(out)
	}
	if id == "xash3d" {
		return out // cada mod é uma pasta de jogo
	}
	if id == "sam" {
		if game == "" {
			return out
		}
		root := filepath.Join(filepath.Dir(filepath.Dir(game)), "Mods")
		entries, _ := os.ReadDir(root)
		for _, e := range entries {
			if e.IsDir() {
				out = append(out, item(e.Name(), filepath.Join(root, e.Name())))
			}
		}
		return sorted(out)
	}
	exts := map[string]string{
		"uzdoom":  ".wad .pk3 .pk7 .deh .bex",
		"doom64":  ".wad .pk3",
		"ecwolf":  ".pk3 .pk7 .wad",
		"raze":    ".grp .zip .pk3 .pk7",
		"nblood":  ".grp .zip .pk3 .ini",
		"eduke32": ".grp .zip .pk3 .pk4",
	}[id]
	walk(dir, 2, func(path string, e fs.DirEntry) {
		n := strings.ToLower(e.Name())
		if !e.IsDir() && !iwads[n] && strings.Contains(" "+exts+" ", " "+filepath.Ext(n)+" ") {
			out = append(out, item(e.Name(), path))
		}
	})
	return sorted(out)
}

func hasData(dir string) bool {
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		switch strings.ToLower(filepath.Ext(e.Name())) {
		case ".pak", ".pk3", ".pk4", ".dat", ".dll", ".cfg":
			return true
		}
	}
	return false
}

// single indica os ports que aceitam só um mod por vez.
func single(id string) bool {
	_, ok := mainPak[id]
	return ok || id == "sam" || id == "psydoom"
}

// command devolve o executável, os argumentos e a pasta de trabalho.
func command(id, exe, game string, mods []string, extra string) (string, []string, string) {
	work := filepath.Dir(exe)
	gameDir := filepath.Dir(game)
	var a []string
	ext := func(p string) string { return strings.ToLower(filepath.Ext(p)) }
	switch id {
	case "uzdoom", "doom64":
		a = []string{"-iwad", game}
		var files, dehs []string
		for _, m := range mods {
			if e := ext(m); e == ".deh" || e == ".bex" {
				dehs = append(dehs, m)
			} else {
				files = append(files, m)
			}
		}
		if len(files) > 0 {
			a = append(append(a, "-file"), files...)
		}
		if len(dehs) > 0 {
			a = append(append(a, "-deh"), dehs...)
		}
	case "raze":
		a = []string{"-iwad", game}
		for _, m := range mods {
			a = append(a, "-file", m)
		}
	case "ecwolf":
		work = gameDir
		a = []string{"--data", strings.TrimPrefix(ext(game), ".")}
		for _, m := range mods {
			a = append(a, "--file", m)
		}
	case "nblood", "eduke32":
		a = []string{"-j", gameDir}
		if id == "eduke32" {
			a = append(a, "-gamegrp", filepath.Base(game))
		}
		for _, m := range mods {
			if ext(m) == ".ini" {
				a = append(a, "-j", filepath.Dir(m), "-ini", filepath.Base(m))
			} else {
				a = append(a, "-g", m)
			}
		}
	case "psydoom":
		a = []string{"-cue", game}
		for _, m := range mods {
			a = append(a, "-datadir", m)
		}
	case "xash3d":
		a = []string{"-game", filepath.Base(gameDir)}
	case "sam":
		exe, work = game, gameDir
		for _, m := range mods {
			a = append(a, "+game", filepath.Base(m))
		}
	default:
		root := filepath.Dir(gameDir)
		switch id {
		case "quake1":
			a = []string{"-basedir", root}
		case "quake2":
			a = []string{"-datadir", root}
		default:
			a = []string{"+set", "fs_basepath", root}
		}
		for _, m := range mods {
			n := filepath.Base(m)
			switch {
			case id == "quake1" && (strings.EqualFold(n, "hipnotic") || strings.EqualFold(n, "rogue")):
				a = append(a, "-"+strings.ToLower(n))
			case id == "quake1":
				a = append(a, "-game", n)
			case id == "quake2":
				a = append(a, "+set", "game", n)
			default:
				a = append(a, "+set", "fs_game", n)
			}
		}
	}
	return exe, append(a, splitArgs(extra)...), work
}
