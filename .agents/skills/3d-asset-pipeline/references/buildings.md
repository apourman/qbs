# Buildings

First decide which kind this is. They look alike and have different runtime
contracts.

| Kind | What the runtime needs | Shape of the output |
| --- | --- | --- |
| Static landmark | Nothing moves; recognisable from far away | One mesh, or a few |
| Gameplay building | Parts that rise, work, break or switch on their own | Named parts, each with a pivot |
| Modular city kit | Many copies, varied and cheap | Repeating pieces on a grid, instanced |

When a project has never sent a building through its pipeline, start with a
static landmark. It proves geometry, materials, export and distance views
with no construction or collapse to get wrong.

## Static landmark

Silhouette comes first: it has to be told apart from its neighbours at the
farthest gameplay distance. Judge the plain dark shape before adding surface.

## Gameplay building

Read the runtime record that consumes it before drawing anything. It commonly
needs:

- parts in construction order, kept separate when the game animates them
  one by one;
- a deliberate pivot for each part that turns, slides or falls;
- windows and lamps as their own glow meshes when the game switches them off;
- attachment points for lights, smoke, fire, steam and interaction;
- footprint, height, and which way the front faces.

Merging parts saves draw calls and loses all of this, so merge only what the
runtime never touches alone.

## Modular city kit

Build for reuse: pieces that meet cleanly on the project's grid, enough
variation that repeats do not show, instancing, and a simpler far version that
keeps the same openings and shadow. Keep any project-wide recolouring or
damage shader working; a piece with its own baked material drops out of it.

## Surfaces

Build the condition the picture shows, and add none of your own. A clean, flat
or painted building stays that way. A worn one needs what is easily missed:
chipped edges, streaks where rain runs, soot where smoke rises, grime in
corners and gaps, wet or shiny patches, and the near-black tones these leave.

Where Look says that light comes from the game, build it too: lit windows and
lamps as glow with the light they cast, and contact shadow where walls meet the
ground and under overhangs, baked into the asset when the engine does not give
it.

Work out the texel density before choosing textures. A 20 m square building
10 m tall has about 1,200 m² of wall and roof, so one 2048 px atlas gives at
best 1.7 cm a pixel, which is blurry up close. Use shared tileable materials,
trim sheets and decals for the large areas; bake ambient occlusion or small
repeated props.

Sizes tuned on people do not carry over: bake cage distances, bevel widths and
the size below which a detail is dropped all need values for a building.

For a bolder far look, a second texture channel blended in by distance costs
less than a second mesh.
