# Asset profile template

Copy what is below the line to `docs/asset-profile.md` in the project and
commit it. Fill it from the repository first, then from the user. Write
`unknown` for what neither has settled, and `provisional` beside a value the
user has not approved. Delete a line that cannot apply. Where another document
already holds a fact, such as an art-direction record, link it instead of
copying it.

---

# Asset profile

Checked against commit `<sha>` on `<date>`.

## Tools

- Modelling tool and version:
- Engine, version and renderer:
- Source of truth (scripts, scene files):
- Build command, and how it shows that it finished:
- Export format:
- Shared machine resources, such as a graphics card, and how builds take turns:

## Scale and axes

- Units:
- Up and forward, in the modelling tool and in the engine:
- Origin convention:
- Grid size, typical footprints and heights:

## Files

- Asset source:
- Shared helpers:
- Generated output, and whether it is committed:
- Approved concepts:
- Naming:
- Import settings:

## Kinds of asset

One block for each kind the project has:

- Kind:
- Example to follow:
- Code that loads it, and the record it must satisfy:
- Named parts, pivots, attachment points:
- Construction, damage or animation:
- Collision:
- Detail levels and distances:
- Budget (triangles, textures, materials) by distance:

## View

How the player will see things: from which sides, how close, and in
perspective, isometric or side-on?

- Projection, and whether the camera turns:
- Sides and states the player can see:
- Usual and nearest distance, and the lens:

## Look

Taken from the approved pictures.

- Edges and outlines:
- Shading and shine:
- Light: painted on the model, coming from the game, or both:
- Pixel or cube size:
- Palette:
- What the engine adds (shaders, outlines, filtering):

## Materials

- Shared and tileable materials, trim sheets, decals:
- Baking:
- Recolouring or switching at run time:

## Performance

- Target hardware and frame time:
- Test scene and how to measure it:

## Art direction

- Setting, palette, materials:
- What each colour or shape means:
- Never:
- Accessibility:
- Who approves a look, and how (one at a time, in the game):

## Licences

- Allowed:
- Textures taken from the approved pictures:
- Where sources, authors and licences are recorded:
