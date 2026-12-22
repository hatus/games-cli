# Grava docs/assets/blocks.gif. Rode com `make gif`, que prepara o .dev/demo/,
# põe o games de mentira (scripts/demo/games) no PATH e aponta
# GAMES_CLI_CONF e GAMES_CLI_DB para lá.

Output docs/assets/blocks.gif

Set Shell bash
Set FontSize 18
# linha de altura par: com altura ímpar, o ▒ sai cinza em linhas alternadas
Set LineHeight 1.05
Set Width 800
Set Height 540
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
Type "games blocks"
Sleep 500ms
Enter

# a partida: o autopilot.py encaixa as peças
Sleep 17s

# sai gravando os pontos e mostra o recorde
Type "q"
Sleep 1s
Enter
Sleep 400ms
Type "games scores blocks"
Sleep 300ms
Enter
Sleep 3500ms
