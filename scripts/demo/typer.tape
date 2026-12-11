# Grava docs/assets/typer.gif e docs/assets/typer.png. Rode com `make gif`, como
# o snake.tape. Ctrl+T não chega ao jogo: manda o autopilot.py começar a digitar.

Output docs/assets/typer.gif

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
Type "games --version && clear"
Enter
Sleep 2s
Type "clear"
Enter
Show

Sleep 500ms
Type "games typer"
Sleep 500ms
Enter
Sleep 1500ms

# escolhe 10 palavras em vez de 25
Down
Sleep 1200ms

Ctrl+T
Sleep 5s
Screenshot docs/assets/typer.png
# o resultado e os recordes
Wait+Screen@30s /Resultado/
Sleep 2500ms
Ctrl+R
Sleep 3500ms
Escape
Sleep 800ms
Escape
Sleep 600ms
Escape
Sleep 800ms
