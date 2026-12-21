package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/shytikov/lagom/internal/epub"
	"github.com/shytikov/lagom/internal/reader"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stderr))
}

func run(args []string, stderr io.Writer) int {
	flags := flag.NewFlagSet("lagom", flag.ContinueOnError)
	flags.SetOutput(stderr)
	tokenRunes := flags.Int("token-runes", reader.DefaultTokenRunes, "average target runes per text token")
	speed := flags.Int("speed", reader.DefaultSpeed, "starting speed in tokens per second")
	flags.Usage = func() {
		fmt.Fprintln(stderr, "EPUB reader\n\nUsage: lagom [options] <book.epub>")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if flags.NArg() != 1 {
		flags.Usage()
		return 2
	}
	if *tokenRunes < 1 {
		fmt.Fprintln(stderr, "lagom: -token-runes must be at least 1")
		return 2
	}
	if *speed < reader.MinSpeed || *speed > reader.MaxSpeed {
		fmt.Fprintf(stderr, "lagom: -speed must be between %d and %d tokens per second\n", reader.MinSpeed, reader.MaxSpeed)
		return 2
	}

	book, err := epub.Open(flags.Arg(0))
	if err == nil {
		_, err = tea.NewProgram(reader.New(book, *tokenRunes, *speed), tea.WithAltScreen(), tea.WithMouseCellMotion()).Run()
	}
	if err != nil {
		fmt.Fprintf(stderr, "lagom: %v\n", err)
		return 1
	}
	return 0
}
