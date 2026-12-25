package cli

// Reading the user's typed lines in the background.

import (
	"bufio"
	"io"
	"time"
)

// readRetryDelay is waited before reading again after a failed read.
const readRetryDelay = 20 * time.Millisecond

// readLines delivers each line of r until done is closed. The channel is closed
// once the input has ended.
//
// One failed read does not end the input: on a Windows console the interrupt key
// makes the pending read report the end of the input although the user is still
// there. Input that has really ended fails again at once.
func readLines(r io.Reader, done <-chan struct{}) <-chan string {
	lines := make(chan string)
	go func() {
		reader := bufio.NewReader(r)
		failures := 0
		for failures < 2 {
			line, err := reader.ReadString('\n')
			if err == nil {
				failures = 0
			} else {
				failures++
			}
			if line != "" {
				select {
				case lines <- line:
				case <-done:
					return
				}
			}
			if err != nil {
				select {
				case <-time.After(readRetryDelay):
				case <-done:
					return
				}
			}
		}
		close(lines)
	}()
	return lines
}
