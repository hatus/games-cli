"""Proxy pty que joga sozinho, só para gravar os GIFs do README.

Roda o comando num pty, repassa a saída para o terminal de verdade e a entrada
do terminal para o jogo, e lê a tela com pyte para guiar a cabeça da cobrinha
até a fruta ou para digitar o texto do typer.

Uso: autopilot.py <binário do games> snake|typer. Quem chama é o
scripts/demo/games, dentro do `make gif`. Reconhece a cobrinha pelas cores de
draw.go (HEAD, BODY), o tabuleiro pela borda e o cursor do typer pelo vídeo
reverso: se o desenho mudar, ajuste aqui.
"""
import fcntl
import os
import pty
import random
import select
import signal
import struct
import sys
import termios
import time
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


class Snake:
    """Vai atrás da fruta."""

    def __init__(self):
        self.last, self.cur = None, None

    def input(self, data):
        return data

    def screen(self, scr, fd):
        b = board(scr)
        if not b:
            return
        head, fruit, body = read_state(scr, b)
        if head is None or head == self.last:
            return
        last, self.last = self.last, head
        if last is not None and abs(head[0] - last[0]) + abs(head[1] - last[1]) == 1:
            self.cur = (head[0] - last[0], head[1] - last[1])
        if self.cur is None:
            return
        d = choose(head, fruit, body, self.cur, b[2], b[3])
        if d != self.cur:
            os.write(fd, KEYS[d])
            self.cur = d

    def tick(self, scr, fd):
        pass


class Typist:
    """Digita a letra sob o cursor, em ritmo de gente. Começa no Ctrl+T do tape,
    que não chega ao jogo, e para quando o cursor some (o resultado)."""

    TYPO = 9  # a partir desta tecla, uma letra sai errada para mostrar o erro

    def __init__(self):
        self.typing, self.keys, self.missed, self.due = False, 0, False, 0.0

    def input(self, data):
        if b"\x14" in data:
            self.typing, self.keys, self.missed = True, 0, False
        return data.replace(b"\x14", b"")

    def screen(self, scr, fd):
        pass

    def tick(self, scr, fd):
        if not self.typing or time.monotonic() < self.due:
            return
        # o cursor é o único vídeo reverso do typer (drawWord, em draw.go)
        char = next((c.data for y in range(scr.lines) for c in
                     (scr.buffer[y][x] for x in range(scr.columns)) if c.reverse), None)
        if char is None:
            self.typing = False
            return
        self.keys += 1
        if not self.missed and self.keys >= self.TYPO and char != " ":
            char, self.missed = "x" if char != "x" else "z", True
        os.write(fd, char.encode())
        self.due = time.monotonic() + random.uniform(0.09, 0.19)


def main():
    pilot = {"snake": Snake, "typer": Typist}[sys.argv[2]]()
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
    try:
        while True:
            r, _, _ = select.select([fd, stdin], [], [], 0.02)
            if stdin in r:
                os.write(fd, pilot.input(os.read(stdin, 1024)))
            if fd in r:
                try:
                    data = os.read(fd, 65536)
                except OSError:
                    break
                if not data:
                    break
                os.write(sys.stdout.fileno(), data)
                stream.feed(data)
                pilot.screen(scr, fd)
            pilot.tick(scr, fd)
    finally:
        termios.tcsetattr(stdin, termios.TCSAFLUSH, saved)
        _, status = os.waitpid(pid, 0)
    sys.exit(os.waitstatus_to_exitcode(status))


if __name__ == "__main__":
    main()
