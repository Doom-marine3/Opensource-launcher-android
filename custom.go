package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"image"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Custom guarda o nome e a capa que a pessoa escolheu para um jogo.
type Custom struct {
	Name  string `json:"name,omitempty"`
	Cover string `json:"cover,omitempty"` // nome do arquivo dentro de "covers"
}

var coverFile = regexp.MustCompile(`^[0-9a-f]{16}\.png$`)

// gameState devolve o estado do port se o jogo existir na lista dele.
func gameState(c Config, id, game string) *State {
	for _, p := range ports {
		if p.ID == id && c.Ports[id] != nil {
			if find(view(p, *c.Ports[id]).Games, game) {
				return c.Ports[id]
			}
		}
	}
	return nil
}

// dropCover apaga o arquivo de capa se nenhum jogo o usa mais.
func dropCover(c Config, file string) {
	if file == "" {
		return
	}
	for _, s := range c.Ports {
		for _, cu := range s.Custom {
			if cu.Cover == file {
				return
			}
		}
	}
	os.Remove(filepath.Join(base, "covers", file))
}

func setCustom(s *State, game string, cu Custom) {
	if s.Custom == nil {
		s.Custom = map[string]Custom{}
	}
	if cu == (Custom{}) {
		delete(s.Custom, game)
	} else {
		s.Custom[game] = cu
	}
}

func customRoutes(m *http.ServeMux, api func(string, http.HandlerFunc)) {
	fail := func(w http.ResponseWriter, s string) { reply(w, map[string]string{"error": s}) }

	api("/api/coverimg", func(w http.ResponseWriter, r *http.Request) {
		f := r.URL.Query().Get("f")
		if !coverFile.MatchString(f) {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "max-age=31536000, immutable")
		http.ServeFile(w, r, filepath.Join(base, "covers", f))
	})

	// recebe a capa já reduzida em PNG pela interface
	api("/api/cover", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4<<20))
		if err != nil {
			fail(w, "Imagem grande demais.")
			return
		}
		cfg, format, err := image.DecodeConfig(strings.NewReader(string(data)))
		if err != nil || format != "png" || cfg.Width > 1024 || cfg.Height > 1024 {
			fail(w, "Use uma imagem PNG, JPG, GIF ou WebP válida.")
			return
		}
		c := load()
		s := gameState(c, r.URL.Query().Get("port"), r.URL.Query().Get("game"))
		if s == nil {
			fail(w, "Jogo não encontrado.")
			return
		}
		sum := sha256.Sum256(data)
		name := hex.EncodeToString(sum[:8]) + ".png"
		os.MkdirAll(filepath.Join(base, "covers"), 0o755)
		if err := os.WriteFile(filepath.Join(base, "covers", name), data, 0o644); err != nil {
			fail(w, "Não consegui salvar a capa: "+err.Error())
			return
		}
		game := r.URL.Query().Get("game")
		cu := s.Custom[game]
		old := cu.Cover
		cu.Cover = name
		setCustom(s, game, cu)
		if err := save(c); err != nil {
			fail(w, "Não consegui salvar: "+err.Error())
			return
		}
		if old != name {
			dropCover(c, old)
		}
		reply(w, map[string]string{})
	})

	api("/api/custom", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		var in struct {
			Port       string `json:"port"`
			Game       string `json:"game"`
			Name       string `json:"name"`
			ClearCover bool   `json:"clearCover"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(w, err.Error())
			return
		}
		c := load()
		s := gameState(c, in.Port, in.Game)
		if s == nil {
			fail(w, "Jogo não encontrado.")
			return
		}
		name := strings.TrimSpace(in.Name)
		for utf8.RuneCountInString(name) > 80 {
			_, n := utf8.DecodeLastRuneInString(name)
			name = name[:len(name)-n]
		}
		cu := s.Custom[in.Game]
		old := cu.Cover
		cu.Name = name
		if in.ClearCover {
			cu.Cover = ""
		}
		setCustom(s, in.Game, cu)
		if err := save(c); err != nil {
			fail(w, "Não consegui salvar: "+err.Error())
			return
		}
		if in.ClearCover {
			dropCover(c, old)
		}
		reply(w, map[string]string{})
	})
}
