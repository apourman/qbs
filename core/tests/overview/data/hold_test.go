package data_test

import (
	"runtime"
	"testing"
	"time"

	"github.com/apourman/qbs/core/overview/data"
	"github.com/apourman/qbs/tools/testkit/machine"
)

func TestStartsForOneFolderTakeTurns(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "windows" {
		t.Skip("only Linux and Windows have an icon that two clicks can start twice")
	}
	records := data.Records{Dir: t.TempDir()}
	release := records.Hold("/home/me/code")
	records.Hold("/home/me/other")() // which waits for nobody

	second := make(chan func())
	go func() { second <- records.Hold("/home/me/code") }()
	select {
	case <-second:
		t.Fatal("two starts for one folder at once")
	case <-time.After(200 * time.Millisecond):
	}
	release()
	select {
	case release := <-second:
		release()
	case <-time.After(machine.Patience):
		t.Fatal("the second start still waits after the first let go")
	}
}
