package domain_test

import (
	"strings"
	"testing"

	notes "github.com/apourman/qbs/core/notes/domain"
)

// Every key and password here is made up.
func TestPasswordsThatPeopleWriteAreFound(t *testing.T) {
	for _, text := range []string{
		"Password: hunter2!",
		"**Password:** `Tr0ub4dor&3`",
		"- password is Blue42Horse.",
		"| Router | admin | x |\n| Password | s3cretbox |",
		"PASSWORD=abc123def",
		"passwort: Käse2026",
		"Mot de passe: soleil99",
		"PIN: 4821",
		"The pin code is 90210.",
		"pw = 12345678",
		"postgres://me:kitchen@db.example.com/recipes",
		"https://me:x9y8z7@example.com",
		"-----BEGIN OPENSSH PRIVATE KEY-----\nb3Bl",
	} {
		if found := notes.Secrets("research/a.md", []byte("# A\n\n"+text+"\n"), nil, nil); len(found) == 0 {
			t.Errorf("nothing found in %q", text)
		} else if found[0].Line < 3 {
			t.Errorf("%q is said to be on line %d", text, found[0].Line)
		}
	}
	for _, text := range []string{
		"Password: required, at least eight letters.",
		"The password is wrong when the box turns red.",
		"password: <your password>",
		"password: ${DB_PASSWORD}",
		"password: ********",
		"password: 8-20 characters",
		"password: user.password",
		"const password = hashPassword(input)",
		"See https://example.com/a:b@c and mail me@example.com",
		"pin: GPIO17 and spinning: 12345",
		"Passwords: see [the vault](https://example.com/vault)",
	} {
		if found := notes.Secrets("research/a.md", []byte(text), nil, nil); len(found) > 0 {
			t.Errorf("%q is said to hold %s", text, found[0].What)
		}
	}
}

func TestFilesOfKeysAndClosedFilesAreFound(t *testing.T) {
	for _, path := range []string{"research/.env", "artifacts/x/prod.env", "backlog/items/assets/id_ed25519", "specs/a/server.pem", "research/all.kdbx", "research/Password: hunter2!.md"} {
		if len(notes.Secrets(path, []byte("x"), nil, nil)) == 0 {
			t.Errorf("nothing found in %s", path)
		}
	}
	for _, path := range []string{"research/environment.md", "specs/keys/spec.md", "artifacts/index.md"} {
		if found := notes.Secrets(path, []byte("x"), nil, nil); len(found) > 0 {
			t.Errorf("%s is said to be %s", path, found[0].What)
		}
	}
	png := "\x89PNG\r\n\x1a\n\x00\x00\xff\xfe"
	if found := notes.Secrets("backlog/items/assets/a.png", []byte(png), nil, nil); len(found) > 0 {
		t.Errorf("a picture is said to hold %s", found[0].What)
	}
	if found := notes.Secrets("backlog/items/assets/a.png", []byte(png+"\nPassword: hunter2!\n"), nil, nil); len(found) == 0 {
		t.Error("nothing is found in the text of a picture")
	}
	if found := notes.Secrets("research/a.zip", []byte("PK\x03\x04\xff\xfe"), nil, nil); len(found) != 1 || found[0].What != notes.Closed {
		t.Errorf("a packed file: %+v", found)
	}
}

func TestAFindingIsKnownByWhatWasFoundAndNeverSaysIt(t *testing.T) {
	in := func(text string) notes.Finding { return notes.Secrets("a.md", []byte(text), nil, nil)[0] }
	one, moved, other := in("password: hunter2!"), in("More text.\n\npassword: hunter2!"), in("password: hunter3!")
	if one.Mark != moved.Mark || one.Mark == other.Mark {
		t.Errorf("marks %s, %s and %s", one.Mark, moved.Mark, other.Mark)
	}
	if strings.Contains(one.What+one.Mark, "hunter") {
		t.Errorf("it says what it found: %+v", one)
	}
}

func TestBranchesHaveNamesThatGitTakes(t *testing.T) {
	for dir, want := range map[string]string{
		"/x/recipe-box-0123456789ab.git": "recipe-box-0123456789ab",
		"/x/My notes: a..b-01.git":       "My-notes-a-b-01",
		"/x/-odd~name^-01.git":           "odd-name-01",
		"/x/Rezepte für zwei-01.git":     "Rezepte-für-zwei-01",
	} {
		if got := notes.Branch(dir); got != want {
			t.Errorf("%s: %q, want %q", dir, got, want)
		}
	}
	sent := notes.Sent{Branch: "a--b-01"}
	for _, want := range []string{"a--b-01--2", "a--b-01--3"} {
		if sent.Branch = sent.Next(); sent.Branch != want {
			t.Errorf("got %q, want %q", sent.Branch, want)
		}
	}
	for name, fine := range map[string]bool{"qbs-notes": true, "notes_2.0": true, "": false, "a/b": false, "../x": false, "a b": false, "x.git": false, "-x": false} {
		if (notes.RepositoryRefusal(name) == "") != fine {
			t.Errorf("%q: %q", name, notes.RepositoryRefusal(name))
		}
	}
}
