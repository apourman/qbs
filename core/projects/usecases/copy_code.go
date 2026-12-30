package usecases

import (
	"errors"
	"io/fs"
	"path"
	"strings"

	projects "github.com/apourman/qbs/core/projects/domain"
)

// tries is how often CopyCodeUseCase has the code sent to GitHub, pausing
// between, before it gives up. The first can fail while the key is new.
const tries = 10

// CopyCodeInput names the project, its code folder and its repository on
// Forgejo. A project that there is already has its Repository left empty: it is the one that
// origin leads to.
type CopyCodeInput struct {
	HostCodeInput
	Repository projects.Repository
}

// CopyCodeUseCase makes Forgejo keep a private copy of a project's code on
// GitHub. Forgejo signs in with a key of its own that opens only that copy.
type CopyCodeUseCase struct {
	checkout projects.Checkout
	forgejo  projects.Forgejo
	github   projects.GitHub
	pause    func()
}

// NewCopyCodeUseCase returns the use case over checkout and the two hosts. It
// calls pause before it tries again to send the code.
func NewCopyCodeUseCase(checkout projects.Checkout, forgejo projects.Forgejo, github projects.GitHub, pause func()) CopyCodeUseCase {
	return CopyCodeUseCase{checkout, forgejo, github, pause}
}

// Execute returns the copy once it holds the same code. Only then does the code
// folder name it as a remote, since the page takes that for a copy. It can be run again,
// which sends what the copy lacks.
func (u CopyCodeUseCase) Execute(in CopyCodeInput) (projects.Repository, error) {
	from := in.Repository
	if from.Name == "" {
		origin, err := u.checkout.Remote(in.Dir, "origin")
		if err != nil {
			return projects.Repository{}, err
		}
		var ours bool
		if from, ours = u.forgejo.Named(origin); !ours {
			return projects.Repository{}, errors.New("Its code is not in the Forgejo that qbs works with yet. Save it there first.")
		}
	}
	copied, err := u.repository(path.Base(from.Name), in.Project.About, from)
	if err != nil {
		return copied, err
	}
	copies, err := u.forgejo.Copies(from)
	if err != nil {
		return copied, err
	}
	address := "git@github.com:" + copied.Name + ".git"
	there := false
	for _, one := range copies {
		// One that signs in with a token, as the new-project skill makes it, needs no key.
		there = there || one.Key == "" && strings.EqualFold(one.To, copied.Name)
	}
	if !there {
		kept, err := u.forgejo.Copy(from, address)
		if err != nil {
			return copied, err
		}
		if err := u.github.Allow(copied, kept.Key); err != nil {
			return copied, err
		}
	}
	if err := u.send(from, copied); err != nil {
		if copies, again := u.forgejo.Copies(from); again == nil {
			for _, one := range copies {
				if strings.EqualFold(one.To, copied.Name) && one.Problem != "" {
					return copied, errors.New("Forgejo could not send the code to GitHub: " + one.Problem)
				}
			}
		}
		return copied, err
	}
	if err := u.checkout.DeclineCopy(in.Dir, false); err != nil {
		return copied, err
	}
	if known, err := u.checkout.Remote(in.Dir, "github"); err != nil || known != "" {
		return copied, err
	}
	return copied, u.checkout.AddRemote(in.Dir, "github", copied.Address)
}

// repository returns the private repository on GitHub for the copy of from, made when
// missing. Forgejo overwrites what is in it, so one that was there is taken only when
// Forgejo has all that its branches of the same names have.
func (u CopyCodeUseCase) repository(name, about string, from projects.Repository) (projects.Repository, error) {
	found, err := u.github.Repository(name)
	if errors.Is(err, fs.ErrNotExist) {
		return u.github.Create(name, about)
	}
	if err != nil {
		return found, err
	}
	mine := false
	if !found.Empty {
		there, err := u.github.Branches(found)
		if err != nil {
			return found, err
		}
		here, err := u.forgejo.Branches(from)
		if err != nil {
			return found, err
		}
		for branch, head := range there {
			if _, both := here[branch]; !both {
				continue
			}
			if mine, err = u.forgejo.Has(from, head); err != nil {
				return found, err
			} else if !mine {
				break
			}
		}
	}
	if refusal := found.Refusal("GitHub", mine); refusal != "" {
		return found, errors.New(refusal)
	}
	return found, nil
}

// send has Forgejo bring copied up to date until it has every branch of from.
func (u CopyCodeUseCase) send(from, copied projects.Repository) error {
	var err error
	for try := range tries {
		if try > 0 {
			u.pause()
		}
		if err = u.forgejo.Update(from); err != nil {
			continue
		}
		on, onErr := u.github.Branches(copied)
		want, wantErr := u.forgejo.Branches(from)
		if err = errors.Join(onErr, wantErr); err == nil && len(want) > 0 && holds(on, want) {
			return nil
		}
	}
	if err != nil {
		return err
	}
	return errors.New("The code has not reached GitHub yet. Try again in a minute.")
}
