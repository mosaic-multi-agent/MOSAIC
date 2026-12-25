package cli

// Agreement of the user before results are dropped.

import (
	"bufio"
	"fmt"
	"strings"
)

// confirm reports whether the user agrees to what was just shown. --yes agrees
// in advance. Without a user who can answer, nothing is read and the answer is
// no. Only "y" or "yes" agrees.
func confirm(inv parsedInvocation, o Options, question string) bool {
	if inv.boolFlags["yes"] {
		return true
	}
	if !o.Interactive || o.Input == nil {
		fmt.Fprintln(o.Stderr, "there is no terminal to ask for confirmation; pass --yes to agree")
		return false
	}
	fmt.Fprintf(o.Stderr, "%s [y/N] ", question)
	// A read error leaves what was read; anything but agreement cancels, and so
	// does an interrupt.
	read := make(chan string, 1)
	go func() {
		line, _ := bufio.NewReader(o.Input).ReadString('\n')
		read <- line
	}()
	var answer string
	select {
	case answer = <-read:
	case <-o.Interrupts:
	}
	fmt.Fprintln(o.Stderr)
	switch strings.TrimSpace(answer) {
	case "y", "yes":
		return true
	default:
		return false
	}
}
