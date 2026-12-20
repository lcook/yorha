// SPDX-License-Identifier: BSD-2-Clause
//
// Copyright (c) Lewis Cook <hi@lcook.net>

package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"

	"github.com/lcook/yorha/internal/disk"
	"github.com/lcook/yorha/internal/installer"
	"github.com/lcook/yorha/internal/logger"
	"github.com/lcook/yorha/internal/version"
)

func main() {
	var (
		dryrun = flag.Bool("d", false, "Enable dryrun operations")
		log    = logger.New(false)
	)

	flag.Parse()

	log.Printf("yorha installer (ver:%s)\n", version.Build)

	if !*dryrun {
		for _, dep := range []string{
			"podman",
			"ostree",
			"parted",
			"mkfs.vfat",
			"mkfs.xfs",
		} {
			_, err := exec.LookPath(dep)
			if err != nil {
				log.Errorf(
					"Required dependency '%s' not found. Please install the package and try again",
					dep,
				)
			}
		}
	} else {
		log.Printf(
			"%sRunning operations in dry-mode, no changes will be committed to disk%s\n",
			"\033[1m",
			"\033[0m",
		)
	}

	disks, err := disk.GetDisks()
	if err != nil {
		log.Printf(
			"Unable to enumerate storage devices: %v",
			err,
		)
	}

	if len(disks) == 0 {
		log.Print("No compatible storage devices detected")
	}

	idx := max(slices.IndexFunc(
		disks,
		func(d disk.DiskEntry) bool { return d.State == "live" },
	), 0)

	var (
		inst *installer.Installer
		size string
	)

	log.Print("Available storage devices:")

	for _, disk := range disks {
		fmt.Printf("  %s\n", disk)
	}

	for {
		selected := log.Inputf(
			"Select target storage device ('?' for details) [%s]:",
			disks[idx].Name,
		)

		if selected == "" {
			selected = disks[idx].Name
		}

		if selected == "?" {
			for _, disk := range disks {
				fmt.Printf("  %s\n", disk)
			}

			continue
		}

		dev := strings.ToLower(selected)
		if !strings.HasPrefix(selected, "/dev") {
			dev = filepath.Join("/dev", selected)
		}

		if !slices.ContainsFunc(
			disks,
			func(d disk.DiskEntry) bool { return d.Path == dev },
		) {
			log.Printf("Device '%s' is not valid", dev)

			continue
		}

		selected = log.Inputf(
			"Confirm selected disk '%s' [y/N]",
			dev,
		)

		answer := strings.ToLower(selected)
		if answer == "" || (answer != "y" && answer != "yes") {
			log.Print("Device selection cancelled")
			continue
		}

		log.Printf(
			"Warning: All data on '%s' will be permanently erased",
			dev,
		)

		selected = log.Inputf(
			"Continue with installation on '%s'? [y/N]",
			dev,
		)

		answer = strings.ToLower(selected)
		if answer == "" || (answer != "y" && answer != "yes") {
			log.Print("Installation cancelled")

			continue
		}

		var partitions installer.Partitions
		if strings.Contains(dev, "nvme") ||
			strings.Contains(dev, "mmcblk") {
			partitions.Boot = dev + "p1"
			partitions.Root = dev + "p2"
			partitions.Var = dev + "p3"
		} else {
			partitions.Boot = dev + "1"
			partitions.Root = dev + "2"
			partitions.Var = dev + "3"
		}

		i := slices.IndexFunc(
			disks,
			func(d disk.DiskEntry) bool { return d.Path == dev },
		)

		selected = log.Input(
			"Specify root partition size in GiB [30]:",
		)

		size = strings.TrimPrefix(
			strings.TrimSpace(strings.ToLower(selected)),
			"gib",
		)

		if size == "" {
			size = "30"
		}

		rootsize, err := strconv.Atoi(size)
		if err != nil {
			log.Errorf("Invalid root partition size: %v", err)
		}

		partitions.RootSize = rootsize

		inst = installer.New(disks[i], partitions, *dryrun)

		break
	}

	go func() {
		sc := make(chan os.Signal, 1)
		signal.Notify(
			sc,
			os.Interrupt,
			syscall.SIGINT,
			syscall.SIGTERM,
		)

		switch <-sc {
		case os.Interrupt, syscall.SIGINT, syscall.SIGTERM:
			log.Printf("\nInstallation aborted: exiting installer")

			if !*dryrun {
				if err := unix.Unmount(
					inst.Manager.SysRoot,
					unix.MNT_DETACH,
				); err == nil {
					log.Printf(
						"Unmounted sysroot directory: %s",
						inst.Manager.SysRoot,
					)
				}
			}

			os.Exit(0)
		}
	}()

	inst.Run()

	log.Print(
		"Installation completed successfully. Reboot with: systemctl reboot",
	)
}
