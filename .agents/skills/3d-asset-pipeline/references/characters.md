# Characters and creatures

First decide how it moves.

| Moves as | Suits | Needs |
| --- | --- | --- |
| Skinned skeleton | People, animals, soft bodies | Skeleton, weights, animations |
| Rigid pieces | Machines, armoured or hard-shelled creatures | Named pieces with pivots, moved by code or bones |

Rigid pieces skip weighting altogether, so prefer them when nothing on the
design bends.

## Skeleton and weights

- Use the skeleton the project's animations already target. A new one means
  new animations or retargeting, which is a decision for the user.
- Test weights in several poses, extreme ones included. A rest pose hides
  every weighting fault.
- Give held items their own meshes and mark the grips, so the runtime can
  swap, aim and drop them.

## Scans and code together

A scanned or licensed body saves the hardest work: anatomy, folds, face.
Add what makes the design its own on top, such as armour, straps and gear.
Fit that to the body by measuring its surface, so it follows when the body
changes, instead of placing it by typed-in coordinates.

## Detail levels

- Draw a **full** version that is never exported, and bake it onto the light
  ones. A light mesh then carries bolts, lettering and cut-outs as texture.
- Check the bake cage at each level: too small leaves holes, too large picks
  up neighbouring parts. The far mesh needs a wider one.
- Delete faces that can never be seen, such as a body under armour, after
  testing them in several poses.
- Far away, separate the character from the ground and tell friend from foe
  by shape and brightness.

When surfaces follow a pattern, such as plates, seams or lights, computing
the texture per pixel from the light mesh can replace both the full version
and the bake.

## Extra checks in the engine

- Every animation the runtime plays, at both ends of its range: feet on the
  ground, hands on the grips, no armour through the body.
- A crowd at the size the game really reaches, since skinned characters cost
  by the number on screen.
