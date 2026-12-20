// SPDX-License-Identifier: BSD-2-Clause
//
// Copyright (c) Lewis Cook <hi@lcook.net>

package installer

import (
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"

	"github.com/lcook/yorha/internal/ostree"
)

func (i *Installer) InstallBootloader() {
	_ = i.Manager.Run(
		"Installing GRUB bootloader",
		[]string{
			"grub-install",
			"--target=x86_64-efi",
			fmt.Sprintf(
				"--efi-directory=%s/boot/efi",
				i.Manager.SysRoot,
			),
			"--removable",
			fmt.Sprintf(
				"--boot-directory=%s/boot/efi/EFI",
				i.Manager.SysRoot,
			),
			"--bootloader-id=" + ostree.DefaultStateroot,
			i.Partitions.Boot,
		},
	)

	syspath := "checksum"

	if !i.Manager.Dryrun() {
		deployments, _ := i.Manager.GetDeployments()

		syspath = fmt.Sprintf(
			"%s/ostree/deploy/%s/deploy/%s.0",
			i.Manager.SysRoot,
			ostree.DefaultStateroot,
			deployments[0].Checksum,
		)
	}

	matches, _ := filepath.Glob(
		filepath.Join(syspath, "boot", "*"),
	)

	if !i.Manager.Dryrun() {
		for _, m := range matches {
			_ = os.RemoveAll(m)
		}

		if err := unix.Mount(
			i.Manager.SysRoot+"/boot",
			syspath+"/boot",
			"xfs",
			uintptr(unix.MS_BIND|unix.MS_REC),
			"",
		); err != nil {
			i.Manager.Errorf(
				"Failed to bind-mount boot directory for GRUB installation: %v",
				err,
			)
		}

		//nolint:gosec
		_ = os.MkdirAll(syspath+"/sysroot/ostree", 0o755)

		if err := unix.Mount(
			i.Manager.SysRoot+"/ostree",
			syspath+"/sysroot/ostree",
			"xfs",
			uintptr(unix.MS_BIND|unix.MS_REC),
			"",
		); err != nil {
			i.Manager.Errorf(
				"Failed to bind-mount OSTree directory for GRUB installation: %v",
				err,
			)
		}

		for _, dev := range []string{"/dev", "/proc", "/sys"} {
			if err := unix.Mount(
				dev,
				syspath+dev,
				"",
				uintptr(unix.MS_BIND),
				"",
			); err != nil {
				i.Manager.Errorf(
					"Failed to bind-mount %s into GRUB installation chroot: %v",
					dev,
					err,
				)
			}
		}
	}

	_ = i.Manager.Run(
		"Generating GRUB boot configuration",
		[]string{
			"chroot",
			syspath,
			"/bin/bash",
			"-c",
			"grub-mkconfig -o /boot/efi/EFI/grub/grub.cfg",
		},
	)

	if !i.Manager.Dryrun() {
		_ = os.RemoveAll(i.Manager.SysSetup)
	}
}
