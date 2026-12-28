---
name: 3d-asset-pipeline
description: Build a 3D asset from approved concept art. Use when the user wants a building, character, creature, vehicle, weapon or prop modelled, changed or exported for a game or app, hands over an approved concept to implement, or wants a project's 3D asset profile written.
---

# 3D asset pipeline

Turn an approved design into an asset that fits the project's own tools and
runtime. The concept decides how it looks; the project decides how it is
built. Approved pictures may come from any source: `concept-artist`, a
person, or another tool.

The project's facts live in its **asset profile**, `docs/asset-profile.md`,
committed in its repository: tools, build commands, scale, runtime contracts,
budgets, art direction, licences. This skill holds only what is true in every
project.

## 1. Read the profile

Read the project's agent instructions, then its asset profile. When there is
no profile, write one from
[`references/profile-template.md`](references/profile-template.md): fill in
what the repository shows, ask the user for what only they can decide, and
leave the rest `unknown`. Where the profile and the code disagree, the code is
right; correct the profile.

Two entries steer the rest. Draft both from the approved picture and the game,
and let the user correct them:

- **View:** how the player sees things. It decides which sides you build, how
  fine, and which shots step 6 takes.
- **Look:** edges, outlines, shading, pixel or cube size, palette, and where
  the light lives. It decides what the surface needs and what the engine adds.

Then compare them with [`references/tried.md`](references/tried.md). When this
camera, style, kind of asset or tool is not listed as tried, tell the user so
in one line, go on, and note what stalls for step 8.

**The project's first asset:** when nothing has gone from the modelling tool to
the screen yet, read [`references/first-asset.md`](references/first-asset.md)
and prove the route with a plain box. This needs no approved design, so do it
before or while the pictures are made.

Done when every profile line this asset depends on is a fact you checked or a
named `unknown`, View and Look have the user's answer, and the route to the
screen has carried an asset before.

## 2. Read the concept

Open every image and the hand-off, if there is one. The approved image wins
over text about it, a ticket's or hand-off's included: text keeps the big
shapes and drops the surface and light. Go on only when the user has approved
this design; when the status is unclear, ask.

Take stock of the picture in **crops**: go over it region by region at full
size, since a whole frame hides what a crop shows. Write down what is fixed:
silhouette, proportions and forms, every object on and around the asset down
to the small ones, palette down to its darkest tones, and the surface and light
as the picture shows them. That may be flat colour, brush strokes or an outline
as much as shine, wear or lamplight; put on the list only what is there.

**Measure** the proportions; an eye's guess is far off. Read
[`references/measuring.md`](references/measuring.md) for how to get sizes from
each kind of picture, and add its list of sizes to the notes.

Then write what is left to you, and what no picture shows: sides, and states
such as open or broken. One that changes the design is a question for the user,
not a guess. So is a place where two pictures clearly cannot both be true: ask
which one wins before you build. Settle a few pixels between them yourself.

Keep these lists, and step 4's contract, in one notes file beside the concept,
so that the user can check them.

Done when those three lists are written, everything the crops show of the
asset and its objects is on the fixed list, each size is marked as measured,
given or estimated, and each such question is answered.

## 3. Trace a sibling asset

Follow the closest existing asset, or the plain box when there is no other,
from its source to the screen: source, shared helpers, build script, exporter,
output path, import settings, runtime code that loads it, materials and
shaders, tests. Extend that route. A new route beside it needs a reason you can
name, such as a runtime contract the old one cannot meet.

Done when you can name each file the new asset adds or changes along that route.

Then read the chapter for the asset's kind:

- [`references/buildings.md`](references/buildings.md): buildings, landmarks,
  modular facades, and other architecture.
- [`references/characters.md`](references/characters.md): people, creatures,
  and anything else that moves on a skeleton or as rigid pieces, with what
  they carry.

Props and vehicles have no chapter. A lid, door or wheel needs none either:
make it a named part whose pivot sits on its axis. A hinge outside the
body opens a gap behind the lid; show the user the open state.

When Look says that any light is painted on the asset, also read
[`references/painted.md`](references/painted.md).

## 4. Settle the contract

Before modelling, write down:

- units, axes, facing, origin, bounds;
- named parts, their hierarchy, pivots and attachment points, and which part
  carries what lies across two, such as a lock over a lid's edge;
- materials, and which are shared, recoloured or switched at run time;
- textures and UVs, laid out about as dense on the asset as the picture is;
- detail levels and the distances they change at;
- collision;
- export format, import settings and output path;
- runtime integration: what loads the asset and what it expects;
- the budget, and the scene it is measured in.

Take each value from the profile or the sibling; where neither has one, propose
it and mark it provisional. When no budget covers this
kind of asset, measure a comparable asset and scene, propose one, and mark it
provisional in the profile until the user approves it. With nothing to compare,
propose one from the asset's size on screen at the nearest distance, and report
its cost as unmeasured.

Done when each line has a value or a reason it does not apply, and the user
has answered every question that would change the hierarchy or the look.

## 5. Build from source

- **The source is the asset.** Scripts, or whatever the profile names as the
  source, rebuild the output with one command. Generated files are rebuilt,
  never edited by hand.
- **Separate what is shared from what is this asset's.** Generic helpers,
  the project's export and engine rules, and the asset's own definition each
  have their own place.
- **Draw each detail level from the same source.** One definition that takes
  a level and leaves out small parts beats decimating a finished mesh; keep
  decimation for imported scans.
- **The far view is its own design.** At a few dozen pixels an asset reads by
  silhouette and brightness, so give it bolder shapes and colours, not only
  fewer triangles.
- **Spend detail where the camera is.** Judge it from the real gameplay
  camera, and keep the silhouette whatever else is cut.
- **Prefer the cheapest source of surface detail that holds up:** shared
  tileable materials and trim sheets for large areas, baked or per-pixel
  textures for small unique objects. Take a texture from the approved picture
  itself only where the profile's licences allow it.
- **Record every outside input** as it comes in: source, author, licence.
  Use only what the profile's licence rules allow.

Done when one command rebuilds every output from source and each outside input
is recorded.

## 6. Check it

Run the project's real build, and judge it by its output, not by an exit code:
Blender exits 0 after a script fails, and an engine can abort after an import
that worked. Look for a line the script prints last, and check that the engine
holds this very file.

Then check, in the target engine:

- names, hierarchy, transforms, pivots and materials match the contract;
- the asset imports with the right settings, and the engine picked up this
  build, not a cached one;
- normals, UVs and textures are clean at each detail level, and the change
  between levels does not pop;
- an outline is even and without a gap at the size the player sees. One made as
  a larger copy drawn inside out needs a single normal at each corner. Such a
  copy draws nothing where two pieces meet, so add a line there when the picture
  has one. It also sinks into a surface close behind it, so bring its depth
  nearer the camera without moving it on the screen;
- collision, attachment points and run-time behaviour work;
- the cost in the budget's scene, measured. Triangle counts alone do not show
  it.

Take game screenshots from the concept's own angles, from the gameplay camera,
and from every corner and in every state that View lets the player see. Faults
gather where no picture guided you, so look at those shots as closely as at
the rest.

Compare the first with the approved pictures in matched **crops**: the same
region of each, at the same size, side by side.
[`scripts/compare.py`](scripts/compare.py) makes them all with one command from
a list of regions, kept beside the notes, that covers each thing on the step 2
fixed list; its opening lines show how. Open every sheet it names.

Match **tone** before detail: bring the darkest and brightest numbers together,
not only the middle one and the average, then the colour, then shapes and
surface. The numbered boxes show where to look first. Go object by object down
the fixed list, checking shape, colour, surface and light on each, and list
**every** difference under its sheet's letter or box number.

The goal is as close to the picture as the engine allows, so fix every
difference you can, and follow Look on light:

- **Light from the game:** the scene's light is not the picture's. Tune colour,
  brightness and shine until the crops match, and build the lamps, glow and
  contact shadow the picture shows.
- **Light painted on:** add none in the engine, or the asset is lit twice.
- **Both:** add in the engine only the light the paint does not already carry.

Where a picture shows something that cannot be built, such as two things in one
place, match it from the picture's own camera, hide the cheat where no picture
looks, and report it.

Keep a difference only when something real forces it, such as the budget, a
runtime contract, or a project rule, or when nobody can see it from the nearest
distance in View, and write that reason beside it. A forced difference that
visibly changes the approved design goes under **Stop and ask**.

Once the game holds two or more assets, also check them together with
[`references/set-check.md`](references/set-check.md).

Done when every item on the fixed list has been compared in matched crops,
every other corner and state has been looked at, and each difference left has
its reason.

## 7. Get the look approved

Show the user the matched crops, the whole views, and the differences left
with their reasons. A build that passes every check is still unapproved until
they say so. When they want a different design rather than a closer match,
that is concept work: stop here and return to it.

## 8. Report

Source files changed, the build command and its result, outputs, runtime
integration changes, measured counts, sizes and cost, differences from the
concept left with their reasons, licences added, and anything unmeasured or
untried, named as such. For anything untried, say what stalled and
what the user judged. Update the asset profile with every fact, contract or
budget this asset settled.

## Stop and ask

- The design is not approved, or it conflicts with a project rule.
- The runtime contract is unclear and the answer changes the parts.
- A budget is needed, and there is nothing comparable to measure and no
  approval.
- The only feasible build visibly changes the approved design, for the budget
  or any other reason.
- An input's licence is unclear or not allowed, the approved picture included
  when the texture would come from it.
- The build tool or engine is unavailable, so the result cannot be checked.
