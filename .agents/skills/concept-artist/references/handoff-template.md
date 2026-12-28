# Concept Handoff

## Handoff metadata

- **Project:** [project name]
- **Asset:** [asset name / identifier]
- **Version:** [version]
- **Status:** `exploration | revision_requested | approved | blocked`
- **Approval:** [who approved / explicit approval reference, if available]
- **Date:** [date]
- **Concept source:** [image filenames or stable references]
- **Made with:** [image tool, and what its terms say about using the pictures in a product; `unknown` if not checked]

## Purpose

[What this asset is and what role it serves.]

## Approved visual direction

[Short summary of the approved design. The images remain the primary visual reference.]

## Image set

| File / reference | View | Purpose | Prompt | Notes |
|---|---|---|---|---|
| [image] | Primary three-quarter / hero | Overall design | [prompt or source] | [notes] |
| [image] | Front | Front proportions and features | [prompt or source] | [notes] |
| [image] | Side | Depth and profile | [prompt or source] | [notes] |
| [image] | Rear | Rear features | [prompt or source] | [notes] |
| [image] | Detail | Specific assembly/material | [prompt or source] | [notes] |
| [image] | Gameplay camera | Silhouette/readability | [prompt or source] | [notes] |

Only include views that actually exist. Do not imply missing views were generated.

## Cameras

[Only for pictures painted over a rough shape; leave the section out otherwise.]

| Image | Rough shape's picture | Position and direction | Lens | Known corners |
|---|---|---|---|---|
| [image] | [reference] | [units and axes named] | [vertical angle] | [file or list: point in the shape, pixel in the picture] |

## Sides and states no picture shows

| Side or state | Rule the user approved |
|---|---|
| [inside, when the lid is open] | [plain, empty wood] |

## Design specification

- **Silhouette / massing:** [description]
- **Proportions:** [relative proportions; avoid invented exact dimensions]
- **Primary forms:** [major volumes]
- **Secondary forms:** [supporting structures]
- **Distinctive features:** [recognition cues]
- **Materials:** [visual material intent]
- **Colour palette:** [palette]
- **Lighting / emissive elements:** [intent; painted on the object, coming from the game, or both]
- **Surface condition:** [as the images show it: flat colour, brush strokes, outlines, shine, wear, cleanliness]
- **Camera / perspective:** [view and intended use]

## Fixed decisions

- [Approved element that should not change]
- [Approved element that should not change]

## Flexible decisions

- [Details the downstream stage may resolve]
- [Implementation choices that do not affect the approved appearance]

## Constraints and exclusions

- [Project rules]
- [Features that must not appear]
- [Accessibility/readability requirements]
- [Licensing or source restrictions, if relevant]

## Unknowns and implementation questions

- [Unshown side / hidden structure]
- [Unspecified dimensions]
- [Unresolved functional or gameplay requirement]

The downstream stage must not silently guess on decisions that materially change the design. It should ask the user or document a clearly labeled proposal.

## Cross-view consistency notes

[Call out any mismatches between generated views, which view wins, and what the tool added or chose by itself.]

## Change log

| Version | Change | User decision |
|---|---|---|
| [v1] | [initial concept] | [status] |
