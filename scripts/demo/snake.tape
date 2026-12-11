# Grava docs/assets/snake.gif e docs/assets/snake.png. Rode com `make gif`, que prepara o .dev/demo/,
# põe o games de mentira (scripts/demo/games) no PATH e aponta
# GAMES_CLI_CONF e GAMES_CLI_DB para lá.

Output docs/assets/snake.gif

Set Shell bash
Set FontSize 20
Set Width 720
Set Height 500
Set Padding 16
Set Framerate 24
Set Theme "Catppuccin Mocha"
Set TypingSpeed 80ms
Env TERM "xterm-256color"

Hide
# a primeira execução de um binário novo demora: roda uma vez fora do quadro
Type "games --version && clear"
Enter
Sleep 2s
Type "clear"
Enter
Show

Sleep 500ms
Type "games snake"
Sleep 500ms
Enter

# a partida: o autopilot.py vai atrás das frutas
Sleep 12s
Screenshot docs/assets/snake.png
Sleep 5s

# sai gravando os pontos e mostra o recorde
Type "q"
Sleep 1s
Enter
Sleep 400ms
Type "games scores snake"
Sleep 300ms
Enter
Sleep 3500ms
