"""Puts the same regions of the picture and the game's screenshot side by side, with their tones and colours as numbers.

    blender --background --factory-startup --python-exit-code 1 --python compare.py -- crops.json out

crops.json names, for each picture, the screenshot taken from the same angle and the regions to compare, in the picture's
pixels [left, top, right, bottom]. Its paths start from its own folder.

    {"front.png": {"game": "shots/front.png", "crops": {"lid": [380, 380, 1240, 1010], "handle": [540, 830, 900, 1260]}}}

Each region gets a letter, in order, and one sheet, out/A.png: the picture at the left, the game at the right. A screenshot
of another size is first scaled to the picture's, so it has to be framed like the picture. Under them:

    DARK MID BRIGHT   the 5th, 50th and 95th percentile of brightness, 0 to 255
    R G B             the average colour
    OFF               the game less the picture
    A1, A2, A3        up to three places where the two differ most, boxed on both sides, and by how much

The same numbers are printed with each region's name. What the crop shows around the asset counts too, so give the
screenshot the picture's background or keep regions inside the asset.

It needs numpy and OpenImageIO, which Blender's own Python has; any other Python with both runs it as
python compare.py crops.json out. With nothing after -- it checks itself: uv run --with numpy --with openimageio compare.py"""

import json
import os
import sys
import tempfile

import numpy as np
import OpenImageIO as oiio

SPOT = 20  # of 255: how far apart the average colour of one small square has to be to get a number
SCALE, LINE = 3, 24  # of the lettering, and the height of one line of it

# Blender's Python cannot draw text, so: five rows of three dots a letter, each row one octal digit.
GLYPHS = dict(zip("0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ+-", (
    "75557 26227 71747 71717 55711 74717 74757 71111 75757 75717 25755 65656 34443 65556 74647 74644 34553 55755 72227 "
    "11152 55655 44447 57755 65555 25552 65644 25563 65655 34216 72222 55557 55552 55775 55255 55222 71247 02720 00700").split()))


def _write_on(image, x, y, text):
    """Black letters on a white strip, so they read on anything. What has no letter stays blank."""
    wide = len(text) * 4 * SCALE + SCALE
    x, y = max(0, min(x, image.shape[1] - wide)), max(0, min(y, image.shape[0] - LINE))
    image[y : y + LINE - SCALE, x : x + wide] = 255
    for i, letter in enumerate(text.upper()):
        dots = np.array([[int(row) >> (2 - c) & 1 for c in range(3)] for row in GLYPHS.get(letter, "00000")])
        dots = dots.repeat(SCALE, 0).repeat(SCALE, 1).astype(bool)
        left, top = x + SCALE + i * 4 * SCALE, y + SCALE
        cut = image[top : top + dots.shape[0], left : left + dots.shape[1]]
        cut[dots[: cut.shape[0], : cut.shape[1]]] = 0


def _tones(crop):
    bright = crop @ (0.299, 0.587, 0.114)
    return [*np.percentile(bright, (5, 50, 95)).round().astype(int).tolist(), *crop.reshape(-1, 3).mean(0).round().astype(int).tolist()]


def _spots(a, b):
    """Where the two differ most: (how much, x, y, side) of squares, the worst first. A whole square is averaged, so a
    line a pixel or two aside does not count; the squares overlap by half, so none splits what differs."""
    half = max(4, min(a.shape[:2]) // 16)
    rows, columns = (range(0, length, half) for length in a.shape[:2])

    def sums(image):
        small = np.add.reduceat(np.add.reduceat(image.astype(float), rows, 0), columns, 1)
        return small[1:, 1:] + small[1:, :-1] + small[:-1, 1:] + small[:-1, :-1]

    apart = np.abs(sums(a) - sums(b)).max(-1) / sums(np.ones(a.shape[:2]))
    found = []
    while len(found) < 3 and apart.size and apart.max() >= SPOT:
        row, column = np.unravel_index(apart.argmax(), apart.shape)
        found.append((round(float(apart[row, column])), columns[column], rows[row], 2 * half))
        apart[max(0, row - 3) : row + 4, max(0, column - 3) : column + 4] = 0  # one number for one place
    return found


def compare(a, b, letter, name):
    """The sheet for one region, and its numbers: the picture's, the game's, and the spots."""
    numbers = picture, game, spots = _tones(a), _tones(b), _spots(a, b)
    grow = max(1, 400 // max(a.shape[:2]))  # a small region is shown larger, each pixel as a block
    panels = [crop.repeat(grow, 0).repeat(grow, 1) for crop in (a, b)]
    high, wide = panels[0].shape[:2]
    row = lambda title, values, sign="": title.ljust(8) + "".join(format(v, f"{sign}{w}") for v, w in zip(values, (5, 4, 7, 6, 4, 4)))
    lines = [
        f"{letter} {name}",
        " " * 9 + "DARK MID BRIGHT     R   G   B",
        row("PICTURE", picture),
        row("GAME", game),
        row("OFF", [g - p for p, g in zip(picture, game)], "+"),
        "SPOTS   " + ("  ".join(f"{letter}{i} {much}" for i, (much, *_) in enumerate(spots, 1)) or "NONE"),
    ]
    gap, text = 4 * SCALE, max(map(len, lines)) * 4 * SCALE + 2 * SCALE
    sheet = np.full((LINE + high + LINE * len(lines), max(2 * wide + gap, text), 3), 255, np.uint8)
    for i, panel in enumerate(panels):
        left = i * (wide + gap)
        sheet[LINE : LINE + high, left : left + wide] = panel
        _write_on(sheet, left, 0, f"{letter} {('PICTURE', 'GAME')[i]}")
        inside = sheet[LINE : LINE + high, left : left + wide]
        for n, (_, x, y, side) in enumerate(spots, 1):
            box = inside[y * grow : (y + side) * grow, x * grow : (x + side) * grow]
            for at, colour in enumerate((255, 255, 0, 0)):  # white beside black shows on any colour
                box[at, :] = box[-1 - at, :] = box[:, at] = box[:, -1 - at] = colour
            _write_on(inside, x * grow, y * grow - LINE + SCALE, f"{letter}{n}")
    for i, line in enumerate(lines):
        _write_on(sheet, 0, LINE + high + i * LINE, line)
    return sheet, numbers


def _read(path, like=None):
    """An image as rows of red, green and blue from the top, scaled to the size of `like`."""
    image = oiio.ImageBuf(path)
    spec = image.spec()
    if image.has_error:
        raise ValueError(f"cannot read {path}: {image.geterror()}")
    if like is not None and (spec.height, spec.width) != like.shape[:2]:
        high, wide = like.shape[:2]
        if abs(spec.width / spec.height / (wide / high) - 1) > 0.01:
            raise ValueError(f"{path} is {spec.width} x {spec.height}, not framed like the picture, {wide} x {high}")
        # a filter that never overshoots, or edges would give darker and brighter tones than the screenshot has
        image = oiio.ImageBufAlgo.resize(image, filtername="triangle", roi=oiio.ROI(0, wide, 0, high, 0, 1, 0, spec.nchannels))
    pixels = image.get_pixels(oiio.UINT8)
    return pixels[:, :, :3] if pixels.shape[2] >= 3 else pixels[:, :, :1].repeat(3, 2)


def main(listing, out):
    with open(listing, encoding="utf-8") as file:
        views = json.load(file)
    here = os.path.dirname(os.path.abspath(listing))
    os.makedirs(out, exist_ok=True)
    found = {}
    for path, view in views.items():
        picture = _read(os.path.join(here, path))
        game = _read(os.path.join(here, view["game"]), picture)
        for name, (left, top, right, bottom) in view["crops"].items():
            i = len(found)
            letter = chr(ord("A") + i % 26) * (i // 26 + 1)  # A to Z, then AA: a digit would read as a box
            if not (0 <= left < right <= picture.shape[1] and 0 <= top < bottom <= picture.shape[0]):
                raise ValueError(f"region {name} of {path} is not inside the picture, {picture.shape[1]} x {picture.shape[0]}")
            sheet, found[letter] = compare(picture[top:bottom, left:right], game[top:bottom, left:right], letter, name)
            sheet_path = os.path.join(out, f"{letter}.png")
            if not oiio.ImageBuf(np.ascontiguousarray(sheet)).write(sheet_path):
                raise ValueError(f"cannot write {sheet_path}")
            a, b, spots = found[letter]
            show = lambda t: "{}/{}/{} colour {} {} {}".format(*t)
            print(f"## {letter} {name}: dark/middle/bright picture {show(a)}, game {show(b)}"
                  + "".join(f", {letter}{n} off {much}" for n, (much, *_) in enumerate(spots, 1)))
    print(f"## compare.py made {len(found)} sheets in {out}")
    return found


def _check():
    with tempfile.TemporaryDirectory() as folder:
        picture = np.full((300, 400, 3), 120, np.uint8)
        picture[:, :200] = 40
        picture[:30] = 230
        game = picture.copy()
        game[30:, :200] = 70  # shadows that are not deep enough, which the middle tone does not show
        game[200:240, 280:320] = (200, 60, 60)  # one thing that is not in the picture
        for name, image in (("picture.png", picture), ("same.png", picture), ("game.png", game.repeat(2, 0).repeat(2, 1))):
            assert oiio.ImageBuf(image).write(os.path.join(folder, name)), name
        listing = os.path.join(folder, "crops.json")

        def run(views):
            with open(listing, "w", encoding="utf-8") as file:
                json.dump(views, file)
            return main(listing, os.path.join(folder, "out"))

        found = run({"picture.png": {"game": "game.png", "crops": {"all of it": [0, 0, 400, 300]}},
                     "same.png": {"game": "same.png", "crops": {"all": [0, 0, 400, 300], "corner": [0, 0, 40, 20]}}})
        assert list(found) == ["A", "B", "C"], found
        a, b, spots = found["A"]
        assert a[:3] == [40, 120, 230] and b[:3] == [70, 120, 230], (a, b)  # the screenshot, twice the size, lands on the picture
        assert b[3] - b[4] > a[3] - a[4], (a, b)  # and a red thing shows in the colour
        ((much, x, y, side), *_) = spots
        assert much > 50 and 280 - side < x < 320 and 200 - side < y < 240, spots
        assert found["B"][0] == found["B"][1] and not found["B"][2], found["B"]
        sheet = _read(os.path.join(folder, "out", "A.png"))
        clear = slice(LINE + 120, LINE + 180)  # no square is drawn on these rows between these columns
        assert (sheet[clear, 100:190] == 40).all() and (sheet[clear, 512:602] == 70).all(), "the picture is not left of the game"
        assert (sheet[:LINE] == 0).any() and (sheet[LINE + 300 :] == 0).any(), "no letters"
        for left in (x, 412 + x):  # the worst difference is boxed and numbered on both sides
            assert (sheet[LINE + y + side // 2, left + 2 : left + 4] == 0).all(), "no box"
            assert (sheet[y : LINE + y, left : left + 24] == 0).any(), "no number on the box"
        assert _read(os.path.join(folder, "out", "C.png")).shape[1] >= 800, "a small region is not enlarged"

        for wrong in ({"picture.png": {"game": "game.png", "crops": {"off the edge": [0, 0, 401, 300]}}},
                      {"picture.png": {"game": "out/A.png", "crops": {}}},
                      {"picture.png": {"game": "none.png", "crops": {}}}):
            try:
                run(wrong)
            except ValueError:
                continue
            raise AssertionError(f"took {wrong}")
    print("## compare.py marks what it knows to differ")


if __name__ == "__main__":
    arguments = sys.argv[sys.argv.index("--") + 1 :] if "--" in sys.argv else sys.argv[1:]
    main(*arguments) if arguments else _check()
