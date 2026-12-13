package main

import (
	"embed"
	"net/http"
)

//go:embed seta.png i_dir.png i_game.png i_gear.png t_dir.png t_game.png t_port.png t_mod.png
var helpArt embed.FS

// links das abas de ajuda: só estes endereços podem ser abertos
var links = map[string]string{
	"uzdoom":   "https://github.com/UZDoom/UZDoom/releases",
	"doom64":   "https://doomwiki.org/wiki/Doom64EX-Plus",
	"ecwolf":   "https://ecwolf.drdteam.org/",
	"raze":     "https://github.com/ZDoom/Raze/releases",
	"nblood":   "https://github.com/nukeykt/NBlood",
	"eduke32":  "https://wiki.eduke32.com/wiki/Download_EDuke32",
	"quake1":   "https://icculus.org/twilight/darkplaces/download.html",
	"quake2":   "https://yamagi.org/quake2",
	"quake3":   "https://ioquake3.org",
	"rtcw":     "https://github.com/iortcw/iortcw/releases",
	"dhewm3":   "https://dhewm3.org",
	"psydoom":  "https://github.com/BodbDearg/PsyDoom/releases",
	"xash3d":   "https://github.com/FWGS/xash3d-fwgs",
	"sam":      "https://github.com/tx00100xt/SeriousSamClassic",
	"freedoom": "https://freedoom.github.io",
}

func helpRoutes(m *http.ServeMux, api func(string, http.HandlerFunc)) {
	files := http.FileServer(http.FS(helpArt))
	for _, n := range []string{"seta", "i_dir", "i_game", "i_gear", "t_dir", "t_game", "t_port", "t_mod"} {
		m.Handle("/"+n+".png", files)
	}
	api("/api/link", func(w http.ResponseWriter, r *http.Request) {
		url, ok := links[r.URL.Query().Get("id")]
		if !ok {
			reply(w, map[string]string{"error": "Link desconhecido."})
			return
		}
		if err := openBrowser(url); err != nil {
			reply(w, map[string]string{"error": "Não consegui abrir o navegador: " + err.Error()})
			return
		}
		reply(w, map[string]string{})
	})
}
