// SPDX-License-Identifier: BSD-2-Clause
//
// Copyright (c) Lewis Cook <hi@lcook.net>

package logger

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

const (
	colorReset  = "\033[0m"
	colorYellow = "\033[33m"
)

type Logger struct {
	dry bool
}

func New(d bool) *Logger {
	return &Logger{dry: d}
}

func (l *Logger) Dryrun() bool { return l.dry }

func (l *Logger) Print(msg string) { l.log(msg) }

func (l *Logger) Printf(
	format string,
	args ...any,
) {
	l.log(fmt.Sprintf(format, args...))
}

func (l *Logger) Run(desc string, cmd []string) error {
	if desc != "" {
		fmt.Fprintln(os.Stdout, desc)
	}

	fmt.Fprintf(
		os.Stdout,
		" %s%s%s\n",
		colorYellow,
		strings.Join(cmd, " "),
		colorReset,
	)

	if l.dry {
		return nil
	}

	//nolint:gosec
	execution := exec.Command(cmd[0], cmd[1:]...)

	out, err := execution.CombinedOutput()
	fmt.Fprint(os.Stdout, string(out))

	return err
}

func (l *Logger) Runf(
	cmd []string,
	format string,
	args ...any,
) error {
	return l.Run(fmt.Sprintf(format, args...), cmd)
}

func (l *Logger) Input(prompt string) string {
	fmt.Fprintf(os.Stdout, "%s ", prompt)

	input := bufio.NewScanner(os.Stdin)
	input.Scan()

	return input.Text()
}

func (l *Logger) Inputf(prompt string, args ...any) string {
	return l.Input(fmt.Sprintf(prompt, args...))
}

func (l *Logger) Error(msg string) {
	fmt.Fprintf(os.Stderr, "%s\n", msg)
	os.Exit(1)
}

func (l *Logger) Errorf(format string, args ...any) {
	l.Error(fmt.Sprintf(format, args...))
}

func (l *Logger) log(
	msg string,
) {
	fmt.Fprintf(os.Stdout, "%s\n", msg)
}
