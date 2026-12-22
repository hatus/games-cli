"""Proxy pty que joga sozinho, só para gravar os GIFs do README.

Roda o comando num pty, repassa a saída para o terminal de verdade e a entrada
do terminal para o jogo, e lê a tela com pyte para guiar a cabeça da cobrinha
até a fruta, para digitar o texto do typer ou para encaixar as peças do blocks.

Uso: autopilot.py <binário do games> snake|typer|blocks. Quem chama é o
scripts/demo/games, dentro do `make gif`. Reconhece a cobrinha pelas cores de
draw.go (HEAD, BODY), o tabuleiro pela borda, o cursor do typer pelo vídeo
reverso e as peças do blocks pelo lugar no painel largo: se o desenho mudar,
ajuste aqui.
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


class Blocks:
    """Encaixa as peças em ritmo de gente, planejando a rodada inteira. Guarda o
    próprio tabuleiro: na tela, a prévia cobre as células. Para no q do
    tape."""

    SIDE, SLOTS, BEAM = 8, 3, 40

    def __init__(self):
        self.filled, self.plan, self.due, self.stopped = frozenset(), [], 0.0, False

    def input(self, data):
        # as respostas do terminal ao tcell também chegam por aqui
        self.stopped = self.stopped or data == b"q"
        return data

    def screen(self, scr, fd):
        pass

    def tick(self, scr, fd):
        if self.stopped or time.monotonic() < self.due:
            return
        b = board(scr)
        cursor = b and self.cursor(scr, b)
        if not cursor:
            return
        if not self.plan:
            self.plan = self.choose(self.tray(scr, b))
            if not self.plan:
                return
        slot, x, y, after = self.plan[0]
        wait = random.uniform(0.09, 0.16)
        if not any(">%d<" % (slot + 1) in line for line in scr.display):
            key, wait = b"%d" % (slot + 1), 0.35
        elif cursor != (x, y):
            dx, dy = x - cursor[0], y - cursor[1]
            key = KEYS[((dx > 0) - (dx < 0), 0) if dx else (0, (dy > 0) - (dy < 0))]
        else:
            key, wait = b"\r", 0.45
            self.filled = after
            self.plan.pop(0)
        os.write(fd, key)
        self.due = time.monotonic() + wait

    def cursor(self, scr, b):
        """O canto da prévia, em células."""
        x0, y0, _, h = b
        scale = h // self.SIDE
        cells = [(x, y) for y in range(self.SIDE) for x in range(self.SIDE)
                 if scr.buffer[y0 + y * scale][x0 + x * 2 * scale].data == "▒"]
        return cells and (min(x for x, _ in cells), min(y for _, y in cells))

    def tray(self, scr, b):
        """As peças que restam, como {posição: células}."""
        left, top = b[0] + 2 * b[2] + 2, b[1] + 4
        pieces = {}
        for slot in range(self.SLOTS):
            cells = [(x, y) for y in range(4) for x in range(4)
                     if scr.buffer[top + y][left + 10 * slot + 2 * x].data == "█"]
            if cells:
                pieces[slot] = cells
        return pieces

    def choose(self, pieces):
        """A melhor sequência achada para a rodada: [(posição, x, y, tabuleiro)]."""
        beam, best = [(0, self.filled, pieces, [])], []
        while beam:
            best = beam[0][3]
            grown = []
            for score, filled, rest, moves in beam:
                for slot, cells in rest.items():
                    others = {k: v for k, v in rest.items() if k != slot}
                    for x, y, after, cleared in self.moves(filled, cells):
                        gain = score + 12 * cleared * cleared
                        grown.append((gain, after, others, moves + [(slot, x, y, after)]))
            grown.sort(key=lambda s: s[0] - self.roughness(s[1]), reverse=True)
            beam = grown[:self.BEAM]
        return best

    def moves(self, filled, cells):
        side = range(self.SIDE)
        for y in side:
            for x in side:
                placed = {(x + cx, y + cy) for cx, cy in cells}
                if placed & filled or max(max(p) for p in placed) >= self.SIDE:
                    continue
                now = filled | placed
                rows = [r for r in side if all((c, r) in now for c in side)]
                cols = [c for c in side if all((c, r) in now for r in side)]
                yield x, y, frozenset(p for p in now if p[1] not in rows and p[0] not in cols), len(rows) + len(cols)

    def roughness(self, filled):
        """O contorno entre cheio e vazio: quanto menor, mais espaço inteiro."""
        return sum((x + dx, y + dy) not in filled and 0 <= x + dx < self.SIDE and 0 <= y + dy < self.SIDE
                   for x, y in filled for dx, dy in KEYS)


def main():
    pilot = {"snake": Snake, "typer": Typist, "blocks": Blocks}[sys.argv[2]]()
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
