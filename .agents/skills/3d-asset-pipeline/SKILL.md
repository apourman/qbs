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

Done when every profile line this asset depends on is a fact you checked or a
named `unknown`.

## 2. Read the concept

Open every image and the hand-off, if there is one. The approved image wins
over text about it, a ticket's or hand-off's included: text keeps the big
shapes and drops the surface and light. Go on only when the user has approved
this design; when the status is unclear, ask.

Take stock of the picture in **crops**: go over it region by region at full
size, since a whole frame hides what a crop shows. Write down what is fixed:
silhouette, proportions and forms, every object on and around the asset down
to the small ones, palette down to its darkest tones, materials and how much
each shines, wear and dirt, and light and shadow (lamps, glow, contact
shadow). Then write what is left to you, and what no picture shows. An unseen
side that changes the design is a question for the user, not a guess.

Done when those three lists are written, everything the crops show is on the
fixed list, and each such question is answered.

## 3. Trace a sibling asset

Follow the closest existing asset from its source to the screen: source,
shared helpers, build script, exporter, output path, import settings, runtime
code that loads it, materials and shaders, tests. Extend that route. A new
route beside it needs a reason you can name, such as a runtime contract the
old one cannot meet.

Done when you can name each file the new asset adds or changes along that route.

Then read the chapter for the asset's kind:

- [`references/buildings.md`](references/buildings.md): buildings, landmarks,
  modular facades, and other architecture.
- [`references/characters.md`](references/characters.md): people, creatures,
  and anything else that moves on a skeleton or as rigid pieces, with what
  they carry.

Props and vehicles need only this file, plus the characters chapter when they
have moving parts.

## 4. Settle the contract

Before modelling, write down:

- units, axes, facing, origin, bounds;
- named parts, their hierarchy, pivots and attachment points;
- materials, and which are shared, recoloured or switched at run time;
- textures and UVs;
- detail levels and the distances they change at;
- collision;
- export format, import settings and output path;
- runtime integration: what loads the asset and what it expects;
- the budget, and the scene it is measured in.

Take each value from the profile or the sibling. When no budget covers this
kind of asset, measure a comparable asset and scene, propose one, and mark it
provisional in the profile until the user approves it.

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
  textures for small unique objects.
- **Record every outside input** as it comes in: source, author, licence.
  Use only what the profile's licence rules allow.

Done when one command rebuilds every output from source and each outside input
is recorded.

## 6. Check it

Run the project's real build. Some tools exit 0 after a script fails
(Blender does), so confirm the build finished: a line the script prints last,
or outputs newer than the run started.

Then check, in the target engine:

- names, hierarchy, transforms, pivots and materials match the contract;
- the asset imports with the right settings, and the engine picked up this
  build, not a cached one;
- normals, UVs and textures are clean at each detail level, and the change
  between levels does not pop;
- collision, attachment points and run-time behaviour work;
- the cost in the budget's scene, measured. Triangle counts alone do not show
  it.

Take game screenshots from the concept's own angles and from the gameplay
camera. Compare them with the approved pictures in matched **crops**: the same
region of each, at the same size, side by side. Go object by object down the
step 2 fixed list, checking shape, colour, shine, wear and light on each, and
list **every** difference. A whole-frame comparison hides most of them.

The goal is as close to the picture as the engine allows. Fix every
difference you can: the scene's light is not the picture's, so tune colour,
brightness and shine until the crops match, and build the lamps, glow and
contact shadow the picture shows. Keep a difference only when something real
forces it, such as the budget, a runtime contract, or a project rule, and
write that reason beside it. A difference you would rather keep is a change to
the approved design, so it goes to the user.

Done when every item on the fixed list has been compared in matched crops,
and each difference left names what forces it.

## 7. Get the look approved

Show the user the matched crops, the whole views, and the differences left
with their reasons. A build that passes every check is still unapproved until
they say so. When they want a different design rather than a closer match,
that is concept work: stop here and return to it.

## 8. Report

Source files changed, the build command and its result, outputs, runtime
integration changes, measured counts, sizes and cost, differences from the
concept left with their reasons, licences added, and anything unmeasured or
untried, named as such. Update the asset profile
with every fact, contract or budget this asset settled.

## Stop and ask

- The design is not approved, or it conflicts with a project rule.
- The runtime contract is unclear and the answer changes the parts.
- A budget is needed, and there is nothing comparable to measure and no
  approval.
- The only feasible build visibly changes the approved design, for the budget
  or any other reason.
- An input's licence is unclear or not allowed.
- The build tool or engine is unavailable, so the result cannot be checked.
