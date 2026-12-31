package presentation

import (
	"errors"
	"fmt"
	"io"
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

// SetUp runs qbs setup, which is what opening the download qbs-setup does: after one yes it
// installs qbs for this user and opens it.
func (c Commands) SetUp(args []string, stdout io.Writer) error {
	if len(args) > 0 {
		return errors.New("setup does not accept arguments")
	}
	if c.InstallQbs == nil {
		return errors.New("setup installs qbs on Windows, and this is not Windows")
	}
	return c.boxed("qbs was not installed", func() error { return c.setUp(stdout) })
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
	if _, err := fmt.Fprintln(stdout, "Installing qbs. This window closes by itself."); err != nil {
		return err
	}
	if err := c.addWebView(); err != nil {
		return err
	}
	in := app.InstallQbsInput{Projects: shown.Projects, Open: true}
	done, err := c.InstallQbs.Execute(in)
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
		done, err = c.InstallQbs.Execute(in)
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

// addWebView asks once for the part of Microsoft's that qbs's window needs, where it is missing.
func (c Commands) addWebView() error {
	asks, err := c.AddWebView.Execute(app.AddWebViewInput{})
	if err == nil && asks {
		var yes bool
		yes, err = c.ShowBox.Execute(overview.Box{Kind: overview.Question, Says: "qbs's window needs Microsoft's WebView2 Runtime, which this computer does not have.\n\n" +
			"Download it from Microsoft and install it now? Without it qbs opens in your browser.\n" +
			"Microsoft's terms: " + overview.WebViewTerms})
		if err == nil && yes {
			_, err = c.AddWebView.Execute(app.AddWebViewInput{Yes: true})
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
			done, err = c.SwitchOnSandboxes.Execute(sandboxes.SwitchOnSandboxesInput{Yes: true})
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
