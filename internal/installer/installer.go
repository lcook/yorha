// SPDX-License-Identifier: BSD-2-Clause
//
// Copyright (c) Lewis Cook <hi@lcook.net>

package installer

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/lcook/yorha/internal/disk"
	"github.com/lcook/yorha/internal/images"
	"github.com/lcook/yorha/internal/ostree"
)

type (
	Partitions struct {
		Boot     string
		Root     string
		Var      string
		RootSize int
	}

	Installer struct {
		Target     disk.DiskEntry
		Manager    *ostree.Manager
		Partitions Partitions
	}
)

func New(
	disk disk.DiskEntry,
	partitions Partitions,
	dryrun bool,
) *Installer {
	return &Installer{
		Target: disk,
		Manager: ostree.New(
			ostree.Config{
				SysRoot:     "/mnt",
				SysSetup:    "/mnt/setup",
				SysTree:     "/mnt/setup/root",
				Image:       images.DefaultImage,
				Interactive: true,
			},
			dryrun,
		),
		Partitions: partitions,
	}
}

func (i *Installer) Run() {
	i.StageOne()
	i.StageTwo()
	i.StageThree()
}

func (i *Installer) StageOne() {
	i.WipeDisk()
	i.CreateLayout()
	i.CreateFormat()

	i.Manager.Print("Phase one complete: Storage prepared")
}

func (i *Installer) StageTwo() {
	i.CreateMounts()
	i.CreateRepository()
	i.PatchStorage()

	i.Manager.CreateRootFilesystem()
	i.Manager.CreateLayout()

	i.Manager.Print(
		"Phase two complete: OSTree repository setup and image staged",
	)
}

func (i *Installer) StageThree() {
	i.Manager.DeployImage()

	i.InstallBootloader()

	if !i.Manager.Dryrun {
		if err := unix.Unmount(
			i.Manager.SysRoot,
			unix.MNT_DETACH,
		); err != nil {
			i.Manager.Errorf(
				"Failed to unmount sysroot: %s",
				err.Error(),
			)
		}
	}

	i.Manager.Print(
		"Phase three complete: System deployed and bootloader configured",
	)
}
