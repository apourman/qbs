# Light painted on the asset

Hand-painted work carries its light and shade in the texture, and the engine
shows it unlit. The picture is then the texture's best source.

## Fit the shape first

Before any paint, lay the model's edges over the picture from the picture's own
camera, and move the shape until they meet. Every pixel of misfit becomes a
stray colour later.

## Paint from the picture

When the profile allows it and the picture's camera is known, take each point's
colour from the place where that camera sees it:

- Prefer the picture that faces the point most directly.
- Take a colour only where the picture truly shows that point: nothing in front
  of it in the model, and no other part well in front of it a few pixels away.
- A painting strays a few pixels over its edges. Give each material the range
  of colours it can have, its dark outlines included, and reject what falls
  outside. Judge a pixel with its neighbours, or single ones slip through as
  specks.

Without a known camera, paint or generate the texture and match it in crops.

## Fill what no picture shows

| Hidden place | Take it from |
| --- | --- |
| A narrow edge or bevel | the nearest spot of the same thing that shows |
| The far side of a small round thing | its own near side, mirrored left to right |
| A side with a twin | the twin: mirrored left to right, or half a turn round in the other picture |
| Part of a longer piece | the same piece further along |
| The inside, or a whole surface nobody drew | a clean patch of the same material, away from other parts and their shadows, laid along the surface and darker with depth |
| Anything else | a plain tone of the material, darker further down |

Painted twins are not exact, so allow for a few millimetres between them. Never
mirror top to bottom: the light would come from below. Delete faces that nobody
can ever see.

## Moving parts

- Paint what lies behind a part that moves away, such as the wood behind a lock
  on the lid.
- A shadow painted on one part belongs to the pose in the picture and stays
  behind when the part that casts it moves. Leave a soft one. One that keeps
  the outline of the part looks like a mistake: soften its edge. Show the user
  the state in which it can be seen.
