package main

import (
	"os/exec"
	"sync"
)

// acompanha o jogo aberto para avisar quando ele fecha com erro
var game struct {
	sync.Mutex
	cmd     *exec.Cmd
	crashed bool
}

func startGame(cmd *exec.Cmd) error {
	game.Lock()
	defer game.Unlock()
	game.crashed = false
	if err := cmd.Start(); err != nil {
		game.crashed = true
		return err
	}
	game.cmd = cmd
	go func() {
		err := cmd.Wait()
		game.Lock()
		defer game.Unlock()
		// ignora jogos que o próprio launcher fechou ou substituiu
		if game.cmd == cmd {
			game.cmd = nil
			game.crashed = err != nil
		}
	}()
	return nil
}

func gameCrashed() bool {
	game.Lock()
	defer game.Unlock()
	return game.crashed
}

// closeGame encerra o processo do jogo, se ainda existir, e limpa o aviso.
func closeGame() {
	game.Lock()
	defer game.Unlock()
	if game.cmd != nil {
		game.cmd.Process.Kill()
		game.cmd = nil
	}
	game.crashed = false
}

// gameRunning diz se o jogo aberto pelo launcher ainda está em execução.
func gameRunning() bool {
	game.Lock()
	defer game.Unlock()
	return game.cmd != nil
}
