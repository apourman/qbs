package presentation

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	shared "github.com/apourman/qbs/cli/shared/presentation"
	overview "github.com/apourman/qbs/core/overview/domain"
	app "github.com/apourman/qbs/core/overview/usecases"
	sandboxes "github.com/apourman/qbs/core/sandboxes/usecases"
)

// SwitchOnSandboxes switches on the part of Windows that sandboxes need.
type SwitchOnSandboxes interface {
	Execute(in sandboxes.SwitchOnSandboxesInput) (sandboxes.SwitchedOnSandboxes, error)
}

// InstallForUser installs qbs on Linux for one user.
type InstallForUser interface {
	Execute(in app.InstallForUserInput) (app.InstalledForUser, error)
}

// ShowSandboxes says what this computer lacks for sandboxes.
type ShowSandboxes interface {
	Execute(ctx context.Context) (sandboxes.ShownSandboxes, error)
}

// SetUp runs qbs setup, which is what opening the download qbs-setup does. On Windows it
// installs qbs for this user after one yes and opens it; on Linux, running the download is
// the yes.
func (c Commands) SetUp(args []string, stdout io.Writer) error {
	if len(args) > 0 {
		return errors.New("setup does not accept arguments")
	}
	if c.InstallForUser != nil {
		return c.setUpForUser(stdout)
	}
	if c.InstallQbs == nil {
		return errors.New("setup installs qbs on Windows and on Linux outside WSL, and this is neither")
	}
	return c.boxed("qbs was not installed", func() error { return c.setUp(stdout) })
}

// setUpForUser installs qbs on Linux, and says what sandboxes still lack in the words of
// the Setup page.
func (c Commands) setUpForUser(stdout io.Writer) error {
	done, err := c.InstallForUser.Execute(app.InstallForUserInput{Projects: c.DefaultProjects, BySudo: c.BySudo})
	if err != nil {
		return err
	}
	said := []string{fmt.Sprintf("Installed qbs in %s, for your user only.", shared.Printable(filepath.Dir(done.Program))),
		fmt.Sprintf("It is in the menu of your desktop, and opens the projects in %s.", shared.Printable(done.Projects))}
	if !done.OnPath {
		said = append(said, "A terminal finds it as qbs once you have signed out and in again.")
	}
	// qbs is installed by now, and its Setup page says the same.
	if sandboxes, _ := c.ShowSandboxes.Execute(context.Background()); sandboxes.Help.What != "" {
		said = append(said, "", sandboxes.Help.What)
		if sandboxes.Help.Command != "" {
			said = append(said, "", "    "+sandboxes.Help.Command, "")
		}
		said = append(said, sandboxes.Help.Steps...)
		said = append(said, "")
	}
	if done.Opened {
		said = append(said, "qbs is opening.")
	}
	said = append(said, "To take qbs away again, run: "+shared.Printable(done.Program)+" uninstall")
	_, err = fmt.Fprintln(stdout, strings.Join(said, "\n"))
	return err
}

func (c Commands) setUp(stdout io.Writer) error {
	shown, err := c.ShowInstallation.Execute(app.ShowInstallationInput{Projects: c.DefaultProjects})
	if err != nil {
		return err
	}
	again := ""
	if shown.Installed {
		again = " again"
	}
	yes, err := c.ShowBox.Execute(overview.Box{Kind: overview.Question, Says: fmt.Sprintf("Install qbs%s for your Windows account?\n\n"+
		"It goes into %s, with an icon in the Start menu. No administrator is needed.\n"+
		"It opens the projects in %s.", again, shared.Printable(shown.Folder), shared.Printable(shown.Projects))})
	if err != nil || !yes {
		return err
	}
	if _, err := fmt.Fprintln(stdout, "Installing qbs."); err != nil {
		return err
	}
	if err := c.addWebView(); err != nil {
		return err
	}
	in := app.InstallQbsInput{Projects: shown.Projects, Open: true}
	done, err := c.installShowing(in)
	if err == nil && done.Asks {
		var take bool
		take, err = c.ShowBox.Execute(overview.Box{Kind: overview.CarefulQuestion, Says: fmt.Sprintf(
			"The qbs icon in your Start menu opens qbs in %s. Should it open this qbs on Windows instead?", shared.Printable(done.WSL))})
		if err != nil {
			return err
		}
		in.Icon = app.IconStays
		if take {
			in.Icon = app.IconOpensThisQbs
		}
		done, err = c.installShowing(in)
	}
	if err != nil {
		return err
	}
	if done.NoWindow != nil {
		if _, err := c.ShowBox.Execute(overview.Box{Says: fmt.Sprintf("qbs is installed. It opens in your browser, because its own window was not installed: %s.",
			strings.TrimSuffix(done.NoWindow.Error(), "."))}); err != nil {
			return err
		}
	}
	return c.switchOn()
}

// installShowing runs InstallQbs under a box that says how far its downloads are.
func (c Commands) installShowing(in app.InstallQbsInput) (app.InstalledQbs, error) {
	closeProgress := c.ShowProgress.Execute(overview.Progress{Title: "Installing qbs", Says: "qbs is being installed. This takes a moment."})
	defer closeProgress()
	return c.InstallQbs.Execute(in)
}

// addWebView asks once for the part of Microsoft's that qbs's window needs, where it is missing.
func (c Commands) addWebView() error {
	asks, err := c.AddWebView.Execute(app.AddWebViewInput{})
	if err == nil && asks {
		var yes bool
		yes, err = c.ShowBox.Execute(overview.Box{Kind: overview.Question, Says: "qbs's window needs Microsoft's WebView2 Runtime, which this computer does not have.\n\n" +
			"Download it from Microsoft and install it now? Without it qbs opens in your browser.\n" +
			"Microsoft's terms: " + overview.WebViewTerms})
		if err == nil && yes {
			closeProgress := c.ShowProgress.Execute(overview.Progress{Title: "Installing qbs", Says: "Installing Microsoft's WebView2 Runtime.", Endless: true})
			_, err = c.AddWebView.Execute(app.AddWebViewInput{Yes: true})
			closeProgress()
		}
	}
	if err != nil {
		// qbs works without it, so the installation goes on.
		_, err = c.ShowBox.Execute(overview.Box{Says: "WebView2 was not installed, so qbs opens in your browser: " + err.Error()})
	}
	return err
}

// switchOn asks once for what only an administrator can switch on.
func (c Commands) switchOn() error {
	done, err := c.SwitchOnSandboxes.Execute(sandboxes.SwitchOnSandboxesInput{})
	if err == nil && done.Asks {
		var yes bool
		yes, err = c.ShowBox.Execute(overview.Box{Kind: overview.Question, Says: done.Help.What + "\n\n" +
			"Switch it on now? Windows asks for an administrator, and it works after a restart. Setup in qbs says how to do it later."})
		if err == nil && yes {
			closeProgress := c.ShowProgress.Execute(overview.Progress{Title: "Installing qbs", Says: "Switching Windows Hypervisor Platform on.", Endless: true})
			done, err = c.SwitchOnSandboxes.Execute(sandboxes.SwitchOnSandboxesInput{Yes: true})
			closeProgress()
		}
	}
	if err != nil {
		// qbs is installed by now, and its Setup page says the same.
		_, err = c.ShowBox.Execute(overview.Box{Says: "qbs is installed. " + err.Error()})
		return err
	}
	if done.On {
		_, err = c.ShowBox.Execute(overview.Box{Says: "Windows Hypervisor Platform is switched on. Restart the computer before you start a worker.\n\n" +
			"Does qbs still say then that it is off? Switch virtualization on in the computer's own settings (BIOS or UEFI)."})
	}
	return err
}
