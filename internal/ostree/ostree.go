package ostree

// SPDX-License-Identifier: BSD-2-Clause
//
// Copyright (c) Lewis Cook <hi@lcook.net>

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/lcook/yorha/internal/config"
)

const (
	DefaultStateroot = "yorha"
	DefaultBranch    = "yorha/x86_64/standard"

	KargsDirectory = "/etc/yorha/kargs.d"
)

type Config struct {
	SysRoot     string
	SysSetup    string
	SysTree     string
	Image       string
	Interactive bool
	ForceUpdate bool
	Dryrun      bool
}

func Environment() bool {
	if _, err := os.Stat("/run/ostree-booted"); err != nil {
		return false
	}

	return true
}

func KernelArguments(dir string) ([]string, error) {
	var args []string

	err := filepath.WalkDir(
		dir,
		func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}

			if d.IsDir() {
				return nil
			}

			p, err := config.FromFile[[]string](path)
			if err != nil {
				return err
			}

			args = append(args, p...)

			return nil
		},
	)
	if err != nil {
		return nil, err
	}

	slices.Sort(args)
	args = slices.Compact(args)

	kargs := make([]string, 0, len(args))
	for _, arg := range args {
		kargs = append(kargs, fmt.Sprintf("--karg=%s", arg))
	}

	return kargs, nil
}
