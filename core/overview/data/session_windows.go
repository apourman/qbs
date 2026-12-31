package data

import "os/exec"

// ownSession is for Linux, where alone qbs is installed this way.
func ownSession(*exec.Cmd) {}
