# Light painted on the asset

Hand-painted work carries its light and shade in the texture, and the engine
shows it unlit. The picture is then the texture's best source.

## Paint from the picture

When the profile allows it and the picture's camera is known, take each point's
colour from the place where that camera sees it:

- Prefer the picture that faces the point most directly.
- Take a colour only where the picture truly shows that point: nothing in front
  of it in the model, and nothing well in front of it close by.
- A painting strays a few pixels over its edges. Give each material the range
  of colours it can have, and reject what falls outside, so that no blue lands
  on wood.

Without a known camera, paint or generate the texture and match it in crops.

## Fill what no picture shows

In this order: the mirrored place on the other side; the same part further
along; for a small round thing, its own other side; the nearest spot of the
same thing that shows. Only then a plain tone of the material, darker further
down. Hidden faces that nobody can ever see need none of it: delete them.

## Moving parts

A shadow painted on one part belongs to the pose in the picture. Look for
shadows that a moving part casts on another, since they stay behind when it
moves. Leave them, soften them, or keep them in a layer of their own, and tell
the user which.
