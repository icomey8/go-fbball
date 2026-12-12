// Command tuidrive runs a terminal program in a pseudo-terminal, renders its
// output with a VT emulator, and runs a list of steps against the screen:
//
//	wait=TEXT   wait until TEXT is on screen
//	snap=NAME   save the screen as plain text to OUT/NAME.txt
//	key=KEY     press q, esc, ctrl+c, enter, up, down, left, right, tab, or one character
//	exit=CODE   wait for the program to exit with CODE
//
// Every step is logged to OUT/steps.txt. It exits 1 on the first failed step
// and kills the program if it is still running.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/charmbracelet/x/vt"
	"github.com/creack/pty"
)

var keys = map[string]string{
	"esc": "\x1b", "ctrl+c": "\x03", "enter": "\r", "tab": "\t",
	"up": "\x1b[A", "down": "\x1b[B", "right": "\x1b[C", "left": "\x1b[D",
}

func main() {
	out := flag.String("out", "", "evidence directory (required)")
	cols := flag.Int("cols", 100, "terminal width")
	rows := flag.Int("rows", 30, "terminal height")
	timeout := flag.Duration("timeout", 20*time.Second, "limit for each wait and exit step")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: tuidrive -out DIR [-cols N -rows N -timeout D] -- PROGRAM [ARGS...] -- STEP...")
		flag.PrintDefaults()
	}
	flag.Parse()
	program, steps, ok := splitArgs(flag.Args())
	if *out == "" || !ok {
		flag.Usage()
		os.Exit(2)
	}
	if err := os.MkdirAll(*out, 0o755); err != nil {
		fatal(err)
	}
	logf, err := os.Create(filepath.Join(*out, "steps.txt"))
	if err != nil {
		fatal(err)
	}
	defer logf.Close()
	log := func(format string, a ...any) {
		line := fmt.Sprintf(format, a...)
		fmt.Println(line)
		fmt.Fprintln(logf, line)
	}

	cmd := exec.Command(program[0], program[1:]...)
	cmd.Env = append(os.Environ(), "TERM=xterm-256color")
	tty, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: uint16(*cols), Rows: uint16(*rows)})
	if err != nil {
		fatal(err)
	}
	log("start %q (%dx%d)", strings.Join(program, " "), *cols, *rows)

	term := &screen{emu: vt.NewEmulator(*cols, *rows)}
	go term.feed(tty)
	go io.Copy(tty, term.emu) // answers the program's terminal queries

	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()

	failed := false
	for _, step := range steps {
		if err := run(step, term, tty, exited, *out, *timeout); err != nil {
			log("FAIL  %s: %v", step, err)
			os.WriteFile(filepath.Join(*out, "failure-screen.txt"), []byte(term.text()+"\n"), 0o644)
			failed = true
			break
		}
		log("ok    %s", step)
	}
	if cmd.ProcessState == nil {
		cmd.Process.Kill()
	}
	tty.Close()
	if failed {
		os.Exit(1)
	}
}

// splitArgs splits "PROGRAM [ARGS...] -- STEP..."; flag.Parse already
// consumed the "--" before PROGRAM.
func splitArgs(args []string) (program, steps []string, ok bool) {
	for i, a := range args {
		if a == "--" {
			return args[:i], args[i+1:], i > 0 && i+1 < len(args)
		}
	}
	return nil, nil, false
}

func run(step string, term *screen, tty *os.File, exited chan error, out string, timeout time.Duration) error {
	kind, arg, _ := strings.Cut(step, "=")
	switch kind {
	case "wait":
		deadline := time.Now().Add(timeout)
		for !strings.Contains(term.text(), arg) {
			if time.Now().After(deadline) {
				return fmt.Errorf("%q not on screen after %v", arg, timeout)
			}
			time.Sleep(50 * time.Millisecond)
		}
		return nil
	case "snap":
		time.Sleep(200 * time.Millisecond) // let the frame finish drawing
		return os.WriteFile(filepath.Join(out, arg+".txt"), []byte(term.text()+"\n"), 0o644)
	case "key":
		seq, ok := keys[arg]
		if !ok && len([]rune(arg)) == 1 {
			seq, ok = arg, true
		}
		if !ok {
			return errors.New("unknown key")
		}
		_, err := tty.WriteString(seq)
		return err
	case "exit":
		want, err := strconv.Atoi(arg)
		if err != nil {
			return err
		}
		select {
		case err := <-exited:
			got := 0
			if exitErr, ok := err.(*exec.ExitError); ok {
				got = exitErr.ExitCode()
			} else if err != nil {
				return err
			}
			if got != want {
				return fmt.Errorf("exit code %d, want %d", got, want)
			}
			return nil
		case <-time.After(timeout):
			return fmt.Errorf("still running after %v", timeout)
		}
	}
	return errors.New("unknown step")
}

// screen guards the emulator, which the pty reader writes while steps read.
type screen struct {
	mu  sync.Mutex
	emu *vt.Emulator
}

func (s *screen) feed(r io.Reader) {
	buf := make([]byte, 32*1024)
	for {
		n, err := r.Read(buf)
		s.mu.Lock()
		s.emu.Write(buf[:n])
		s.mu.Unlock()
		if err != nil {
			return
		}
	}
}

func (s *screen) text() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return strings.TrimRight(s.emu.String(), "\n")
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "tuidrive:", err)
	os.Exit(1)
}
