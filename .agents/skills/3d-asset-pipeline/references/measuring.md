# Measuring the picture

Read sizes through the picture's camera. Every way below ends in the same
**list of sizes**, in the notes file beside the concept: the part, its size, and how you got it:
`measured`, `given` by the user, or `estimated`.

## Pick the way

| The picture | How to measure |
| --- | --- |
| Painted over a rough shape of our own, in perspective or isometric (isometric **untried**) | Use the rough shape's camera |
| Perspective, camera unknown | Solve the camera |
| Any other isometric, side-on, or flat front, side or top view | One known length per direction (**untried**) |
| None of these works | Ask for known sizes |

When you use an untried way, say so in the report, with what stalled.

## Our own rough shape

1. Check that the painting kept the framing: compare about ten corners with where
   the rough shape's camera puts them. A style with outlines draws no line at some
   corners, so compare its lines with the rough shape's lines, not with the edges of
   a grey photograph, and read a corner without a line by eye. When any has moved by
   more than about 1% of the picture's width, do not use that camera: solve the
   camera instead, with the rough sizes as guesses, or for an isometric picture go
   to **One known length per direction**.
2. Give that camera, which must stand upright with no lens shift, and its
   top-to-bottom angle to `Picture.known` in
   [`scripts/picture.py`](../scripts/picture.py) and go on with **Lay each side
   flat**. An isometric view has no such angle: move the eye back along its
   direction to about 10,000 times the height the picture shows, and give the angle
   under which that height is seen from there. Check that camera on the plain box
   first.

## Solve the camera

`Picture` in the same script finds the camera from points you can name. Its opening
lines show the calls. It needs an upright perspective camera and the whole,
uncropped picture.

1. Choose twelve points or more, spread over the picture and over near and far:
   corners whose place on the thing you can write down. Enter each size you do not
   know as a named size with a guess, and use what repeats or mirrors, such as four
   equal feet.
2. Fix **one length** that is known, from the user, the profile, or a thing of
   standard size in the picture. Without it, nothing says how large the rest is.
3. Read each pixel from a crop enlarged about five times with a grid over it.
4. Solve, then look at the result:
   - `misses`: one point far worse than the rest is misread or misnamed. Correct it.
   - `off`: up to about 0.2% of the picture's width is a good fit. Stuck above 0.5%
     with every point checked, the picture has no single true camera: use the last
     way.
   - `unsure`: a size with a large value is not settled by your points. Add points
     that show it. When all are large, no length is fixed.

## Lay each side flat

With either camera, `flat` cuts a side out of the picture as if seen straight on,
with a ruler over it. Read the small things there: bands, joints, rivets, openings.

- Lay a part on **its own** surface. A band 2 cm proud of a wall is read on a plane
  2 cm in front of the wall, or it comes out shifted.
- Unroll a curved part by giving `where` the curve, such as an arch by its angle.
- Choose `step` so that the lines stand 50 pixels or more apart.

## Run it

Blender's own Python has all it needs, so nothing is installed. Put the script's
folder on `sys.path`, and use Blender's image library, whose rows start at the top as
the script expects:

```python
import OpenImageIO as oiio
image = oiio.ImageBuf("concept.png").get_pixels(oiio.UINT8)
oiio.ImageBuf(front).write("front.png")   # front = picture.flat(image, ...)
```

To look through the same camera in Blender, set its location to `camera[:3]`, its
rotation to `(pi/2 - pitch, 0, yaw)` from `camera[3:5]`, its sensor fit to
`VERTICAL`, and then its angle to `tall`, in radians. Render at the picture's shape.

Any other Python with numpy runs the script too.

## One known length per direction

In isometric and flat views, things do not shrink with distance, so a length is its
pixels divided by a scale.

1. Find one known length along each direction the picture shows: width, depth and
   height for isometric, two of them for a flat view. Divide its pixels by its size.
2. Measure other lengths only along those directions, each with its own scale. Split
   a slanted length into its parts along them.
3. Measure one more known length as a check. When it is out by more than 2%, the
   picture is not truly isometric or flat: solve the camera instead.

A flat view hides one direction. Take that from another view, or ask.

## Ask for known sizes

When no way fits, or no tool can run the script, tell the user so and ask for the
overall width, depth and height. Take the rest from ratios in the picture and mark
each `estimated`.

## Show it

Draw the listed sizes as lines over the picture, through the same camera or scales
that read them, and correct the list until they meet its edges. Show the user that
picture with the list before you add detail.

Done when each part on the fixed list has a size marked `measured`, `given` or
`estimated`, the lines meet the picture, and the user has been shown both.
