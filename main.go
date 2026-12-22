package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/shytikov/lagom/internal/epub"
	"github.com/shytikov/lagom/internal/reader"
)

// maxStandardInputSize bounds piped input so a runaway producer cannot
// exhaust memory before the reader opens. The reader is fully in memory.
const maxStandardInputSize = 32 << 20

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stderr))
}

// run parses flags, loads the book, and runs the Bubble Tea program.
// It returns a process exit code: 0 on success, 1 on load or runtime
// errors, and 2 on usage errors. Flags must precede the source path.
func run(args []string, stdin io.Reader, stderr io.Writer) int {
	flags := flag.NewFlagSet("lagom", flag.ContinueOnError)
	flags.SetOutput(stderr)
	tokenRunes := flags.Int("token-runes", reader.DefaultTokenRunes, "average target runes per text token")
	speed := flags.Int("speed", reader.DefaultSpeed, "starting speed in tokens per second")
	instant := flags.Bool("instant", false, "show each page immediately")
	flags.Usage = func() {
		fmt.Fprintln(stderr, "Lagom EPUB reader\n\nUsage: lagom [options] <book.epub|->\n       command | lagom [options] -")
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

	book, err := openBook(flags.Arg(0), stdin)
	if err == nil {
		options := []tea.ProgramOption{tea.WithAltScreen(), tea.WithMouseCellMotion()}
		if flags.Arg(0) == "-" {
			// stdin carries the book; Bubble Tea reads keyboard input from the TTY.
			tty, ttyErr := os.OpenFile("/dev/tty", os.O_RDWR, 0)
			if ttyErr != nil {
				fmt.Fprintln(stderr, "lagom: standard input mode requires an interactive terminal")
				return 1
			}
			_ = tty.Close()
			options = append(options, tea.WithInputTTY())
		}
		model := reader.New(book, *tokenRunes, *speed)
		if *instant {
			model = reader.NewInstant(book, *tokenRunes, *speed)
		}
		_, err = tea.NewProgram(model, options...).Run()
	}
	if err != nil {
		fmt.Fprintf(stderr, "lagom: %v\n", err)
		return 1
	}
	return 0
}

// openBook loads an EPUB file, or reads all of stdin when source is "-".
// Piped input is normalized to one section: CRLF and lone CR become LF,
// tabs become spaces, and other control characters are dropped. Metadata
// and heading formatting are unavailable in this mode.
func openBook(source string, stdin io.Reader) (epub.Book, error) {
	if source != "-" {
		return epub.Open(source)
	}
	data, err := io.ReadAll(io.LimitReader(stdin, maxStandardInputSize+1))
	if err != nil {
		return epub.Book{}, fmt.Errorf("read standard input: %w", err)
	}
	if len(data) > maxStandardInputSize {
		return epub.Book{}, fmt.Errorf("standard input exceeds %d MiB", maxStandardInputSize>>20)
	}
	input := strings.ReplaceAll(string(data), "\r\n", "\n")
	input = strings.ReplaceAll(input, "\r", "\n")
	text := strings.Map(func(r rune) rune {
		switch {
		case r == '\n':
			return r
		case r == '\t':
			return ' '
		case unicode.IsControl(r):
			return -1
		default:
			return r
		}
	}, input)
	text = strings.TrimSpace(text)
	if text == "" {
		return epub.Book{}, fmt.Errorf("standard input has no readable text")
	}
	return epub.Book{
		Title:    "Standard input",
		Sections: []epub.Section{{Text: text}},
	}, nil
}
