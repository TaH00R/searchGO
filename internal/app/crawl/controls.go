package crawl

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"strings"

	crawler "search-engine/internal/crawl/engine"
)

type crawlController interface {
	State() crawler.LifecycleState
	Pause() error
	Resume() error
	Stop() error
}

func applyControl(controller crawlController, action string) error {
	switch action {
	case "pause":
		return controller.Pause()
	case "resume":
		return controller.Resume()
	case "stop":
		return controller.Stop()
	default:
		return fmt.Errorf("unknown action: %s", action)
	}
}

func printControlHelp(output io.Writer) {
	fmt.Fprintln(output, "Commands: pause, resume, status, stop, help (Enter to submit)")
}

func executeControlCommand(controller crawlController, command string, output io.Writer) bool {
	command = strings.ToLower(strings.TrimSpace(command))
	switch command {
	case "status":
		fmt.Fprintf(output, "[CONTROL] State: %s\n", controller.State())
	case "help":
		printControlHelp(output)
	case "":
	case "pause", "resume", "stop", "exit", "quit":
		if command == "exit" || command == "quit" {
			command = "stop"
		}
		if err := applyControl(controller, command); err != nil {
			fmt.Fprintf(output, "[CONTROL] %v\n", err)
			return true
		}
		fmt.Fprintf(output, "[CONTROL] %s requested\n", command)
		return command != "stop"
	default:
		fmt.Fprintf(output, "[CONTROL] Unknown command: %s; type help\n", command)
	}
	return true
}

func runInteractiveControls(ctx context.Context, controller crawlController, input io.Reader, output io.Writer) {
	if ctx.Err() != nil || controller.State() == crawler.StateFinished {
		return
	}
	printControlHelp(output)
	scanner := bufio.NewScanner(input)
	scanner.Buffer(make([]byte, 1024), 4096)
	for scanner.Scan() {
		if ctx.Err() != nil || controller.State() == crawler.StateFinished {
			return
		}
		if !executeControlCommand(controller, scanner.Text(), output) {
			return
		}
	}
	if err := scanner.Err(); err != nil && ctx.Err() == nil {
		fmt.Fprintf(output, "[CONTROL] Input error: %v\n", err)
	}
}

func cancellationOnly(err error) bool {
	if err == context.Canceled {
		return true
	}
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		children := joined.Unwrap()
		if len(children) == 0 {
			return false
		}
		for _, child := range children {
			if !cancellationOnly(child) {
				return false
			}
		}
		return true
	}
	if wrapped, ok := err.(interface{ Unwrap() error }); ok {
		return cancellationOnly(wrapped.Unwrap())
	}
	return false
}
