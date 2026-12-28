# The first asset in a project

Nothing shows yet how an asset gets from the modelling tool to the screen, so
prove that route with a plain box before any detail depends on it.

1. Write the smallest build: one source file for the box, one command that
   exports it and brings it into the engine.
2. Make the box 1.0 wide, 0.6 deep and 0.5 high in the project's unit, with one
   small block on its front and another on the right as you face that front.
   Stand it on the floor.
3. Load it in the engine and print its bounds and those of the two blocks. They
   show the scale, which way is up, front and right, and where the origin sits.
4. Run the build a second time without a change, and once with a fault in the
   source. The first must still pass and the second must fail; both go wrong
   easily when the check trusts file dates or exit codes. A hash of the file or
   its source, read back in the engine, settles it.
5. Write the route into the profile: tools, build command, how it shows that it
   finished, units and axes on both sides, folders.

Keep the box. The next asset follows its route in step 3, and it answers
"is it the asset or the route?" when something looks wrong.

Done when the engine shows the box at the right size, standing on the floor and
facing the way the profile says, from one command.
