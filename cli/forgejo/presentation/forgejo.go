// Package presentation runs qbs git-credential, with which Git asks for the key of the
// Forgejo that comes with qbs.
package presentation

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	forgejo "github.com/apourman/qbs/core/forgejo/usecases"
)

// ReadForgejoKey is the use case behind it.
type ReadForgejoKey interface {
	Execute(ctx context.Context, host string) (forgejo.ForgejoKey, error)
}

// Commands runs qbs git-credential.
type Commands struct{ ReadForgejoKey ReadForgejoKey }

// GitCredential answers Git as its credential helpers do: it reads what Git wants a
// password for, and writes it, or nothing. args is what Git wants: only get is answered,
// since qbs keeps what there is to keep.
func (c Commands) GitCredential(args []string, in io.Reader, stdout io.Writer) error {
	if len(args) != 1 {
		return errors.New("git-credential is for Git, which says whether to get, store or erase")
	}
	if args[0] != "get" {
		return nil
	}
	asked := map[string]string{}
	for lines := bufio.NewScanner(in); lines.Scan() && lines.Text() != ""; {
		name, value, _ := strings.Cut(lines.Text(), "=")
		asked[name] = value
	}
	if asked["protocol"] != "http" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	key, err := c.ReadForgejoKey.Execute(ctx, asked["host"])
	if err != nil || key.Key == "" {
		return err
	}
	_, err = fmt.Fprintf(stdout, "username=%s\npassword=%s\n", key.User, key.Key)
	return err
}
