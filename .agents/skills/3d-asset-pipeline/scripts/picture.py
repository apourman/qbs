"""Reads sizes off a perspective picture: finds the camera it was drawn from, then where its pixels lie on the thing.

    from picture import Picture
    hut = Picture((1600, 900), {"deep": 5, "high": 2},                  # sizes nobody knows yet, each a guess
        [((640, 455), (-2, 0, 0)),                                     # a pixel, and the point of the hut it shows
         ((742, 231), lambda s: (2, s["deep"], s["high"])), ...])      # the same, where a size decides the point
    hut.off, hut.misses                          # pixels it is off by: overall, and at each point
    hut.sizes, hut.unsure                        # the sizes, and about how far out each may be; a large one is not settled
    hut.at((810, 640), z=0)                      # the point that pixel shows on the floor
    hut.pixel((1, 2, 0.5))                       # where a point shows in the picture
    hut.flat(image, lambda u, v: (u, 0, v), (-2, 2), (0, 3), 100, 0.5)  # a side as if seen straight on, ruled
    Picture.known((1600, 900), eye, target, 32) # a camera you know already: where it stands, what it looks at, degrees from top to bottom

Axes: x to the right, y to the back, z up, in any unit. Pixels count from the top left. The camera has to stand upright
and look through the middle of the picture, so give it the whole picture, not a cut-out.

It needs only numpy, which Blender's own Python has. Run by itself it checks itself: uv run --with numpy picture.py"""

import math

import numpy as np


class Picture:
    def __init__(self, size, sizes, points):
        pixels = np.array([pixel for pixel, _ in points], float)
        names, guess = list(sizes), np.array(list(sizes.values()), float)
        if pixels.size <= 6 + len(names):
            raise ValueError(f"{len(points)} points cannot settle a camera and {len(names)} sizes")

        def stands(values):
            its = dict(zip(names, values))
            return np.array([where(its) if callable(where) else where for _, where in points], float)

        def misses(v):
            x, y, deep = _seen(size, v[:6], stands(v[6:]))
            if v[5] <= 0 or deep.min() <= 0:  # it would see things behind its back
                return np.full(pixels.size, 1e6)
            return (np.stack([x, y], -1) - pixels).ravel()

        # From one side a wrong camera can look nearly right, so start from all round, near and far.
        points_at = stands(guess)
        middle, reach = points_at.mean(0), np.linalg.norm(points_at - points_at.mean(0), axis=1).max()
        spread = np.linalg.norm(pixels - pixels.mean(0), axis=1).max()
        tries = []
        for yaw in np.arange(8) * math.pi / 4:
            for pitch in (0.1, 0.6):
                for tall in (15, 45):
                    focal = size[1] / 2 / math.tan(math.radians(tall) / 2)
                    eye = middle - _turned(yaw, pitch)[2] * focal * reach / spread
                    tries.append(_solve(misses, np.array([*eye, yaw, pitch, focal, *guess]), 12))
        best = sorted(tries, key=lambda found: found[0])[:4]
        v = min((_solve(misses, v, 200) for _, v in best), key=lambda found: found[0])[1]

        self.size, self.camera, self.sizes = size, v[:6], dict(zip(names, v[6:].tolist()))
        self.misses = np.linalg.norm(misses(v).reshape(-1, 2), axis=1)
        self.off = float(np.sqrt((misses(v) ** 2).mean()))
        slope = _slope(misses, v)
        scale = np.linalg.norm(slope, axis=0) + 1e-12
        spreads = np.linalg.inv((slope / scale).T @ (slope / scale) + 1e-10 * np.eye(len(v)))  # huge where the points settle nothing
        self.unsure = dict(zip(names, (np.sqrt(np.diag(spreads)) / scale * max(self.off, 1))[6:].tolist()))

    @classmethod
    def known(cls, size, eye, target, tall):
        self = cls.__new__(cls)
        x, y, z = np.subtract(target, eye)
        focal = size[1] / 2 / math.tan(math.radians(tall) / 2)
        self.size, self.camera = size, np.array([*eye, math.atan2(-x, y), math.atan2(-z, math.hypot(x, y)), focal])
        return self

    @property
    def tall(self):
        """How many degrees it sees from top to bottom."""
        return math.degrees(2 * math.atan(self.size[1] / 2 / self.camera[5]))

    def pixel(self, points):
        """Where one point shows, or many shaped (..., 3)."""
        return np.stack(_seen(self.size, self.camera, points)[:2], -1)

    def at(self, pixel, **plane):
        """The point a pixel shows on the plane where x, y or z is so much."""
        ((axis, value),) = plane.items()
        right, up, ahead = _turned(*self.camera[3:5])
        ray = ahead + (right * (pixel[0] - self.size[0] / 2) - up * (pixel[1] - self.size[1] / 2)) / self.camera[5]
        i = "xyz".index(axis)
        away = (value - self.camera[i]) / ray[i] if ray[i] else -1
        if away <= 0:
            raise ValueError(f"pixel {pixel} never meets {axis} = {value}")
        return self.camera[:3] + ray * away

    def flat(self, image, where, across, up, fine, step):
        """A side of the thing cut out of the picture as if seen straight on, `fine` pixels a unit, ruled every `step`, each fifth line thicker.

        The image is an array of rows, from the top. `where` turns the distances across and up into points shaped (..., 3):
        lambda u, v: (u, -0.3, v) is an upright front. Across runs from left to right and up from bottom to top, each (from, to).
        A pixel that something else covers shows that instead, and what stands proud of the surface is drawn shifted."""
        u = np.linspace(*across, round(abs(across[1] - across[0]) * fine) + 1)
        v = np.linspace(*up[::-1], round(abs(up[1] - up[0]) * fine) + 1)
        points = np.stack(np.broadcast_arrays(*where(*np.meshgrid(u, v))), -1)
        x, y = np.moveaxis(self.pixel(points).round().astype(int), -1, 0)
        out = image[y.clip(0, image.shape[0] - 1), x.clip(0, image.shape[1] - 1), :3]  # no alpha, or the dark lines vanish
        for lines, along in ((out.swapaxes(0, 1), u), (out, v)):  # white beside black shows on any colour
            for k in range(math.ceil(along.min() / step - 1e-6), math.floor(along.max() / step + 1e-6) + 1):
                i, thick = int(abs(along - k * step).argmin()), 1 if k % 5 else 3
                lines[i : i + thick], lines[i + thick : i + 2 * thick] = 255, 0
        return out


def _turned(yaw, pitch):
    """The camera's right, up and ahead."""
    ahead = np.array([-math.sin(yaw) * math.cos(pitch), math.cos(yaw) * math.cos(pitch), -math.sin(pitch)])
    right = np.array([math.cos(yaw), math.sin(yaw), 0])
    return right, np.cross(right, ahead), ahead


def _seen(size, camera, points):
    """Pixels across and down, and how far ahead of the camera."""
    right, up, ahead = _turned(*camera[3:5])
    d = np.asarray(points, float) - camera[:3]
    deep = d @ ahead
    return size[0] / 2 + camera[5] * (d @ right) / deep, size[1] / 2 - camera[5] * (d @ up) / deep, deep


def _slope(misses, v):
    steps = np.diag(1e-6 * np.maximum(abs(v), 1e-3))
    return np.array([(misses(v + h) - misses(v - h)) / (2 * h.sum()) for h in steps]).T


def _solve(misses, v, rounds):
    """The least squares nearest to a first guess (Levenberg-Marquardt), and how far off it is."""
    damp, off = 1.0, (misses(v) ** 2).sum()
    for _ in range(rounds):
        r, slope = misses(v), _slope(misses, v)
        square = slope.T @ slope
        tried = v - np.linalg.solve(square + damp * np.diag(np.diag(square) + 1e-9), slope.T @ r)
        now = (misses(tried) ** 2).sum()
        better = now < off
        done = better and off - now < 1e-9 * off
        if better:
            v, off, damp = tried, now, damp / 3
        else:
            damp *= 3
        if done or damp > 1e12:
            break
    return off, v


def _check():
    size, near = (1600, 900), lambda a, b, by: np.allclose(a, b, atol=by)
    corners = [(x, y, z) for x in (-5, 5) for y in (-6, 0.5, 7) for z in (0, 3)]
    for eye in ((-9, -24, 19), (15, 22, 4)):  # in front and above; behind and low
        real = Picture.known(size, eye, (0, 0, 1.5), 32)
        found = Picture(size, {"deep": 4, "high": 5}, [(real.pixel(c), lambda s, c=c: (c[0], c[1] / 7 * s["deep"], c[2] / 3 * s["high"])) for c in corners])
        assert found.off < 0.01 and near(list(found.sizes.values()), (7, 3), 0.01), (eye, found.off, found.sizes)
        assert near(found.camera[:3], eye, 0.05) and abs(found.tall - 32) < 0.05, (eye, found.camera, found.tall)
        assert near(found.at(found.pixel((2, -4, 0.3)), z=0.3), (2, -4, 0.3), 1e-6)
        assert max(found.unsure.values()) < 0.1, found.unsure

    # One pixel read wrongly stands out, and without one known length nothing says how large the thing is.
    points = [(real.pixel(c) + (40 if i == 3 else 0), c) for i, c in enumerate(corners)]
    assert Picture(size, {}, points).misses.argmax() == 3
    loose = Picture(size, {"all": 1}, [(real.pixel(c), lambda s, c=c: np.multiply(c, s["all"])) for c in corners])
    assert loose.off < 0.01 and loose.unsure["all"] > 10, loose.unsure
    for wrong in (lambda: real.at((1000, 0), z=-99), lambda: Picture(size, {"a": 1}, points[:3])):
        try:
            wrong()
        except ValueError:
            continue
        raise AssertionError("took what it cannot answer")

    # A mark on the front, painted through the camera, comes out where it is when the front is laid flat.
    front = Picture.known((400, 400), (2, -6, 3), (0, 0, 1), 40)
    image = np.full((400, 400, 4), 90, np.uint8)
    x, y = front.pixel((0.5, -1, 1.25)).round().astype(int)
    image[y - 1 : y + 2, x - 1 : x + 2, :3] = (0, 0, 200)
    out = front.flat(image, lambda u, v: (u, -1, v), (-1, 1), (0, 2), 100, 0.4)
    assert out.shape == (201, 201, 3)
    down, along = np.argwhere((out == (0, 0, 200)).all(-1)).mean(0)
    assert near((-1 + along / 100, 2 - down / 100), (0.5, 1.25), 0.02), (along, down)
    assert (out[0, 100] == 255).all() and (out[:, 20] == 255).any(), "no ruler"
    print("## picture.py finds the cameras it knows")


if __name__ == "__main__":
    _check()
