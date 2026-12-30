package usecases_test

import (
	"testing"

	notes "github.com/apourman/qbs/core/notes/domain"
	app "github.com/apourman/qbs/core/notes/usecases"
)

const jotted = notes.Loose + "/Loose notes/idea.md"

func TestMovingALooseNoteKeepsItAndSparesOtherNotes(t *testing.T) {
	const text = "---\r\ntags: x\r\n---\r\n# Idea\r\n"
	for folder, want := range map[string]string{"research": "research/idea.md", "specs": "specs/idea/spec.md"} {
		loose, project := &files{notes: map[string]string{jotted: text}}, &files{notes: map[string]string{}}
		moved, err := app.NewMoveNoteUseCase(loose, project).Execute(app.MoveNoteInput{Path: jotted, Folder: folder})
		if err != nil || moved.Path != want || project.notes[want] != text || len(loose.notes) != 0 {
			t.Errorf("%+v %v %v %v", moved, err, project.notes, loose.notes)
		}
	}
	loose, project := &files{notes: map[string]string{jotted: "one"}}, &files{notes: map[string]string{"research/idea.md": "theirs"}}
	moveNote := app.NewMoveNoteUseCase(loose, project)
	for input, want := range map[app.MoveNoteInput]notes.Refusal{
		{Path: jotted, Folder: "research"}:          notes.Taken,
		{Path: jotted, Folder: "backlog"}:           notes.NoKind,
		{Path: "loose/gone.md", Folder: "research"}: notes.Missing,
		{Path: "research/idea.md", Folder: "specs"}: notes.Missing,
	} {
		if moved, err := moveNote.Execute(input); err != nil || moved.Refusal != want {
			t.Errorf("%+v: %+v %v, want %q", input, moved, err, want)
		}
	}
	if loose.notes[jotted] != "one" || project.notes["research/idea.md"] != "theirs" || len(project.notes) != 1 {
		t.Error(loose.notes, project.notes)
	}
}

func TestALooseNoteThatChangesWhileItMovesStaysLoose(t *testing.T) {
	loose, project := &files{notes: map[string]string{jotted: "one"}}, &files{notes: map[string]string{}}
	loose.meanwhile = func() { loose.notes[jotted] = "two" }
	moved, err := app.NewMoveNoteUseCase(loose, project).Execute(app.MoveNoteInput{Path: jotted, Folder: "research"})
	if err != nil || moved.Refusal != notes.Changed || loose.notes[jotted] != "two" || len(project.notes) != 0 {
		t.Errorf("%+v %v %v %v", moved, err, loose.notes, project.notes)
	}
}
