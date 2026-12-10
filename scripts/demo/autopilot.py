"""Proxy pty que joga a cobrinha sozinho, só para gravar o GIF do README.

Roda o comando num pty, repassa a saída para o terminal de verdade e a entrada
do terminal para o jogo, e lê a tela com pyte para guiar a cabeça até a fruta.

Uso: autopilot.py <binário do games> snake. Quem chama é o scripts/demo/games,
dentro do `make gif`. Reconhece a cobrinha pelas cores de draw.go (HEAD, BODY)
e o tabuleiro pela borda: se o desenho mudar, ajuste aqui.
"""
import fcntl
import os
import pty
import select
import signal
import struct
import sys
import termios
import tty
from collections import deque

import pyte

# headStyle e bodyStyle de draw.go: cores 156 e 71 da paleta de 256
HEAD, BODY = "afff87", "5faf5f"
KEYS = {(0, -1): b"\x1b[A", (0, 1): b"\x1b[B", (1, 0): b"\x1b[C", (-1, 0): b"\x1b[D"}


class Screen(pyte.Screen):
    # o pyte 0.8 quebra com SGR privado (CSI > ... m), que o tcell manda ao abrir
    def select_graphic_rendition(self, *a, private=False, **k):
        if not private:
            super().select_graphic_rendition(*a)


def board(scr):
    """Devolve (x0, y0, largura, altura) em células, ou None."""
    for y in range(scr.lines):
        row = scr.buffer[y]
        for x in range(scr.columns):
            if row[x].data == "╭":
                right = next((i for i in range(x + 1, scr.columns) if row[i].data in "┬╮"), None)
                bottom = next((j for j in range(y + 1, scr.lines) if scr.buffer[j][x].data == "╰"), None)
                if right is None or bottom is None:
                    return None
                return x + 1, y + 1, (right - x - 1) // 2, bottom - y - 1
    return None


def read_state(scr, b):
    x0, y0, w, h = b
    head, fruit, body = None, None, set()
    for cy in range(h):
        row = scr.buffer[y0 + cy]
        for cx in range(w):
            c = row[x0 + 2 * cx]
            if c.data == "🍎":
                fruit = (cx, cy)
            elif c.data == "█" and c.fg == HEAD:
                head = (cx, cy)
            elif c.data == "█" and c.fg == BODY:
                body.add((cx, cy))
    return head, fruit, body


def room(start, blocked, w, h, limit):
    seen, q = {start}, deque([start])
    while q and len(seen) < limit:
        x, y = q.popleft()
        for dx, dy in KEYS:
            n = (x + dx, y + dy)
            if 0 <= n[0] < w and 0 <= n[1] < h and n not in blocked and n not in seen:
                seen.add(n)
                q.append(n)
    return len(seen)


def choose(head, fruit, body, cur, w, h):
    best = None
    for d in KEYS:
        if cur and d == (-cur[0], -cur[1]):
            continue
        n = (head[0] + d[0], head[1] + d[1])
        if not (0 <= n[0] < w and 0 <= n[1] < h) or n in body:
            continue
        space = room(n, body | {head}, w, h, len(body) + 4)
        dist = abs(n[0] - fruit[0]) + abs(n[1] - fruit[1]) if fruit else 0
        key = (space < len(body) + 4, dist, d != cur)
        if best is None or key < best[0]:
            best = (key, d)
    return best[1] if best else cur


def main():
    cols, rows = os.get_terminal_size(sys.stdout.fileno())
    pid, fd = pty.fork()
    if pid == 0:
        os.execvp(sys.argv[1], sys.argv[1:])
    fcntl.ioctl(fd, termios.TIOCSWINSZ, struct.pack("HHHH", rows, cols, 0, 0))
    os.kill(pid, signal.SIGWINCH)
    scr = Screen(cols, rows)
    stream = pyte.ByteStream(scr)
    stdin = sys.stdin.fileno()
    saved = termios.tcgetattr(stdin)
    tty.setraw(stdin)
    last, cur = None, None
    try:
        while True:
            r, _, _ = select.select([fd, stdin], [], [], 0.02)
            if stdin in r:
                os.write(fd, os.read(stdin, 1024))
            if fd in r:
                try:
                    data = os.read(fd, 65536)
                except OSError:
                    break
                if not data:
                    break
                os.write(sys.stdout.fileno(), data)
                stream.feed(data)
                b = board(scr)
                if not b:
                    continue
                head, fruit, body = read_state(scr, b)
                if head is None or head == last:
                    continue
                if last is not None and abs(head[0] - last[0]) + abs(head[1] - last[1]) == 1:
                    cur = (head[0] - last[0], head[1] - last[1])
                last = head
                if cur is None:
                    continue
                d = choose(head, fruit, body, cur, b[2], b[3])
                if d != cur:
                    os.write(fd, KEYS[d])
                    cur = d
    finally:
        termios.tcsetattr(stdin, termios.TCSAFLUSH, saved)
        _, status = os.waitpid(pid, 0)
    sys.exit(os.waitstatus_to_exitcode(status))


if __name__ == "__main__":
    main()
