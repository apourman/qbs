package domain

import (
	"fmt"
	"strings"
)

// WorkNow counts what ends when this qbs does: the workers, and the chats that are at an answer.
type WorkNow struct{ Workers, Chats int }

// Words says to the user who is at work and what becomes of it, or is "" when nobody is.
func (a WorkNow) Words() string {
	var who []string
	if a.Workers > 0 {
		who = append(who, count(a.Workers, "worker"))
	}
	if a.Chats > 0 {
		who = append(who, count(a.Chats, "chat"))
	}
	if who == nil {
		return ""
	}
	verb, their := "are", "Their"
	if a.Workers+a.Chats == 1 {
		verb, their = "is", "Its"
	}
	return fmt.Sprintf("%s %s at work. %s work is saved when qbs restarts, and goes on at Carry on.", strings.Join(who, " and "), verb, their)
}

func count(n int, what string) string {
	if n > 1 {
		what += "s"
	}
	return fmt.Sprintf("%d %s", n, what)
}
