// SPDX-License-Identifier: BSD-2-Clause
//
// Copyright (c) Lewis Cook <hi@lcook.net>

package installer

import (
	"fmt"
	"strings"
)

func (i *Installer) WipeDisk() {
	err := i.Manager.Runf(
		[]string{"wipefs", "-a", i.Target.Path},
		"Preparing storage device (%s)",
		i.Target.Path,
	)
	if err != nil {
		i.Manager.Errorf("Failed to wipe disk: %v", err)
	}
}

func (i *Installer) CreateLayout() {
	var command strings.Builder
	fmt.Fprintf(
		&command,
		"parted -a optimal -s %s -- mklabel gpt ",
		i.Target.Path,
	)

	command.WriteString("mkpart SYS_BOOT fat32 0% 500MiB ")
	command.WriteString("set 1 esp on ")

	fmt.Fprintf(
		&command,
		"mkpart SYS_ROOT xfs 500MiB %dGiB ",
		i.Partitions.RootSize,
	)
	fmt.Fprintf(
		&command,
		"mkpart SYS_VAR xfs %dGiB 100%%",
		i.Partitions.RootSize,
	)

	err := i.Manager.Runf(
		strings.Fields(command.String()),
		"Creating partition layout (%s): boot (500MiB) | root (%dGiB) | var (remaining space)",
		i.Target.Path,
		i.Partitions.RootSize,
	)
	if err != nil {
		i.Manager.Errorf(
			"Failed to create partition layout: %v",
			err,
		)
	}
}

func (i *Installer) CreateFormat() {
	err := i.Manager.Runf(
		[]string{
			"mkfs.vfat",
			"-n",
			"SYS_BOOT",
			"-F",
			"32",
			i.Partitions.Boot,
		},
		"Formatting boot partition (%s)",
		i.Partitions.Boot,
	)
	if err != nil {
		i.Manager.Errorf(
			"Failed to format boot partition: %v",
			err,
		)
	}

	err = i.Manager.Runf(
		[]string{
			"mkfs.xfs",
			"-L",
			"SYS_ROOT",
			"-f",
			i.Partitions.Root,
			"-n",
			"ftype=1",
		},
		"Formatting root partition (%s)",
		i.Partitions.Root,
	)
	if err != nil {
		i.Manager.Errorf(
			"Failed to format root partition: %v",
			err,
		)
	}

	err = i.Manager.Runf(
		[]string{
			"mkfs.xfs",
			"-L",
			"SYS_VAR",
			"-f",
			i.Partitions.Var,
			"-n",
			"ftype=1",
		},
		"Formatting var partition (%s)",
		i.Partitions.Var,
	)
	if err != nil {
		i.Manager.Errorf(
			"Failed to format var partition: %v",
			err,
		)
	}
}
