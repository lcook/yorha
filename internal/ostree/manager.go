// SPDX-License-Identifier: BSD-2-Clause
//
// Copyright (c) Lewis Cook <hi@lcook.net>

package ostree

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/lcook/yorha/internal/device"
	"github.com/lcook/yorha/internal/images"
	"github.com/lcook/yorha/internal/logger"
	"github.com/lcook/yorha/internal/podman"
	"github.com/lcook/yorha/internal/util"
)

type Manager struct {
	Config
	*logger.Logger
}

func New(
	config Config,
	dry bool,
) *Manager {
	return &Manager{config, logger.New(dry)}
}

func (m *Manager) CreateRootFilesystem() {
	context := podman.RootfullContext
	if m.Dryrun() {
		context = podman.RootlessContext
	}

	podman, err := podman.NewClient(context)
	if err != nil {
		m.Error(err.Error())
	}

	if !m.Dryrun() {
		if _, err := os.Stat(m.SysTree); err == nil {
			m.Print("Removing previous staging environment")

			if err := os.RemoveAll(m.SysTree); err != nil {
				m.Error(err.Error())
			}
		}
	}

	var (
		output = m.SysSetup + "/rootfs.tar"
		image  = m.Image
	)

	if m.Interactive {
		var (
			selected      = 0
			dev           = device.Detect()
			deviceOrdered = []device.Device{
				device.DeviceUnknown,
				device.DeviceIntel,
				device.DeviceNVIDIA,
			}
		)

		if dev != device.DeviceUnknown {
			image := images.Images[dev]
			m.Printf(
				"Automatically detected %s graphics device, defaulting to %s",
				device.ToStr(dev),
				image.Name,
			)

			for idx, candidate := range deviceOrdered {
				if images.Images[candidate] == image {
					selected = idx
					break
				}
			}
		}

		m.Print("")

		for {
			for idx, dev := range deviceOrdered {
				image := images.Images[dev]
				m.Printf(
					"[%d] | %s - %s",
					idx,
					image.Name,
					image.Description,
				)
			}

			m.Printf(
				"[%d] | Custom image - Provide your own custom container image\n",
				len(deviceOrdered),
			)

			input := m.Inputf(
				"Select container image [%d]:",
				selected,
			)

			if input == "" {
				input = strconv.Itoa(selected)
			}

			index, err := strconv.Atoi(input)
			if err != nil || index < 0 || index > len(deviceOrdered) {
				continue
			}

			if index == len(deviceOrdered) {
				image = m.Input("Enter image location:")
				if image == "" {
					continue
				}
			} else {
				image = images.Images[deviceOrdered[index]].Name
			}

			break
		}
	}

	var local bool
	if strings.Split(image, "/")[0] == "localhost" {
		local = true
	}

	if !podman.HasLocalImage(image) {
		m.Print("Image not found locally, pulling from registry")

		if !m.Dryrun() {
			if err := podman.PullImage(image); err != nil {
				m.Errorf(
					"Failed to pull container image %s: %v",
					image,
					err,
				)
			}
		}
	} else if !local && !m.ForceUpdate {
		m.Print("Checking for updates")

		if !m.Dryrun() {
			inspect, err := podman.GetImage(image)
			if err != nil {
				m.Error(err.Error())
			}

			remote, err := podman.GetRemoteImage("//" + image)
			if err != nil {
				m.Error(err.Error())
			}

			if inspect.ID == strings.TrimPrefix(
				remote.Digest.String(),
				"sha256:",
			) {
				m.Errorf(
					"Current image is up to date (%s)",
					inspect.ID[0:11],
				)
			}

			m.Printf(
				"Newer version available (local: %s -> remote: %s)",
				inspect.ID[0:11],
				strings.TrimPrefix(remote.Digest.String(), "sha256:")[0:11],
			)

			if err := podman.PullImage(image); err != nil {
				m.Errorf(
					"Failed to pull update: %v",
					err,
				)
			}

			if err := podman.RemoveLocalImage(
				inspect.ID,
			); err != nil {
				m.Errorf(
					"Failed to remove previous image (%s): %v",
					inspect.ID[0:11],
					err,
				)
			}

			m.Printf(
				"Cleaned up previous revision (%s)",
				inspect.ID[0:11],
			)
		}
	}

	m.Print("Initializing staging environment")

	var handle *os.File

	if !m.Dryrun() {
		//nolint:gosec
		if err := os.MkdirAll(m.SysTree, 0o755); err != nil {
			m.Error(err.Error())
		}

		handle, err = util.GetFileDescriptor(output)
		if err != nil {
			m.Error(err.Error())
		}
	}

	m.Print("Exporting image to staging directory")

	if !m.Dryrun() {
		if err := podman.ExportContainer(image, handle); err != nil {
			m.Error(err.Error())
		}
	}

	_ = m.Run("Extracting container root filesystem", []string{
		"tar",
		"xf",
		output,
		"-C",
		m.SysTree,
	})

	if !m.Dryrun() {
		if _, err := os.Stat(output); err == nil {
			if err := os.RemoveAll(output); err != nil {
				m.Error(err.Error())
			}
		}
	}
}

func (m *Manager) CreateLayout() {
	if !m.Dryrun() {
		_, _ = os.Create(m.SysTree + "/etc/machine-id")
		_ = os.Rename(m.SysTree+"/etc", m.SysTree+"/usr/etc")

		for _, file := range []string{
			m.SysTree + "/usr/etc/hostname",
			m.SysTree + "/usr/etc/resolv.conf",
		} {
			if info, err := os.Stat(
				file,
			); err == nil &&
				info.Size() == 0 {
				_ = os.Remove(file)
			}
		}

		_ = os.RemoveAll(m.SysTree + "/home")
		_ = os.Symlink("/var/home", m.SysTree+"/home")

		_ = os.RemoveAll(m.SysTree + "/mnt")
		_ = os.Symlink("/var/mnt", m.SysTree+"/mnt")

		_ = os.RemoveAll(m.SysTree + "/root")
		_ = os.Symlink("/var/roothome", m.SysTree+"/root")

		_ = os.RemoveAll(m.SysTree + "/srv")
		_ = os.Symlink("/var/srv", m.SysTree+"/srv")

		//nolint:gosec
		_ = os.MkdirAll(m.SysTree+"/sysroot", 0o755)
		_ = os.Symlink("/sysroot/ostree", m.SysTree+"/ostree")

		_ = os.RemoveAll(m.SysTree + "/usr/local")
		_ = os.Symlink("/var/usrlocal", m.SysTree+"/usr/local")
	}

	m.Printf("Created OSTree filesystem layout at %s", m.SysTree)
	m.Print("Writing systemd-tmpfiles(8) configuration")

	if !m.Dryrun() {
		//nolint:gosec
		_ = os.WriteFile(
			m.SysTree+"/usr/lib/tmpfiles.d/ostree-0-integration.conf",
			[]byte(`d /var/home 0755 root -
d /var/lib 0755 root -
d /var/log/journal 0755 root -
d /var/mnt 0755 root -
d /var/opt 0755 root -
d /var/roothome 0700 root -
d /var/srv 0755 root -
d /var/usrlocal 0755 root -
d /var/usrlocal/bin 0755 root -
d /var/usrlocal/etc 0755 root -
d /var/usrlocal/games 0755 root -
d /var/usrlocal/include 0755 root -
d /var/usrlocal/lib 0755 root -
d /var/usrlocal/man 0755 root -
d /var/usrlocal/sbin 0755 root -
d /var/usrlocal/share 0755 root -
d /var/usrlocal/src 0755 root -
d /run/media 0755 root `),
			0o644,
		)

		_ = os.Rename(
			m.SysTree+"/var/lib/pacman",
			m.SysTree+"/usr/lib/pacman",
		)

		content, _ := os.ReadFile(m.SysTree + "/usr/etc/pacman.conf")
		lines := strings.Split(string(content), "\n")

		for i, line := range lines {
			if strings.HasPrefix(line, "#DBPath") {
				lines[i] = "DBPath = /usr/lib/pacman/"
			} else if strings.HasPrefix(line, "#IgnoreGroup") {
				lines[i] = "IgnoreGroup = modified"
			}
		}

		//nolint:gosec
		_ = os.WriteFile(
			m.SysTree+"/usr/etc/pacman.conf",
			[]byte(strings.Join(lines, "\n")),
			0o644,
		)

		matches, _ := filepath.Glob(
			filepath.Join(m.SysTree, "var", "*"),
		)
		for _, m := range matches {
			_ = os.RemoveAll(m)
		}

		// The podman service at this point needs to be
		// stopped so that we can export the container storage
		// directories, otherwise block devices will be included

		/*
			err := os.MkdirAll(m.SysTree+"/var/lib", 0o755)
			if err != nil {
				log.Error("COULD NOT MKDIR!!: " + err.Error())
			}

			err = os.Rename(
				m.SysSetup+"/container-tmp",
				m.SysTree+"/var/lib/containers",
			)
			if err != nil {
				log.Error("COULD NOT RENAME!!: " + err.Error())
			}

			os.Remove(m.SysTree + "/var/lib/containers/overlay/backingFsBlockDev")*/
	}

	_ = m.Run(
		"",
		[]string{"chmod u-s", m.SysTree + "/usr/bin/newuidmap"},
	)
	_ = m.Run(
		"",
		[]string{"chmod u-s", m.SysTree + "/usr/bin/newgidmap"},
	)
	_ = m.Run(
		"Restoring user namespace capability on newuidmap",
		[]string{
			"setcap",
			"cap_setuid+eip",
			m.SysTree + "/usr/bin/newuidmap",
		},
	)

	_ = m.Run(
		"Restoring group namespace capability on newgidmap",
		[]string{
			"setcap",
			"cap_setgid+eip",
			m.SysTree + "/usr/bin/newgidmap",
		},
	)
}

func (m *Manager) DeployImage() {
	_ = m.Runf(
		[]string{
			"ostree",
			"commit",
			"--repo=" + filepath.Join(m.SysRoot, "ostree", "repo"),
			"--branch=" + DefaultBranch,
			"--tree=dir=" + m.SysTree,
		},
		"Committing root filesystem to OSTree branch %s",
		DefaultBranch,
	)

	//nolint:prealloc
	var (
		cmd = []string{
			"ostree",
			"admin",
			"deploy",
			"--sysroot=" + m.SysRoot,
		}
		kargs = []string{
			"--karg-none",
			"--karg=root=LABEL=SYS_ROOT",
			"--karg=rw",
		}
	)

	kargsDir := KargsDirectory
	if !Environment() {
		kargsDir = filepath.Join(m.SysTree, "usr", KargsDirectory)
	}

	args, _ := KernelArguments(kargsDir)

	kargs = append(kargs, args...)

	cmd = append(cmd, kargs...)
	cmd = append(cmd, "--os="+DefaultStateroot)
	cmd = append(cmd, "--retain")
	cmd = append(cmd, DefaultBranch)

	_ = m.Run("Deploying OSTree revision", cmd)

	if Environment() {
		_ = m.Run("Updating boot configuration", []string{
			"grub-mkconfig",
			"-o",
			"/boot/efi/EFI/grub/grub.cfg",
		})
	}
}

func (m *Manager) PrintDeployments() {
	deployments, err := m.GetDeployments()
	if err != nil {
		m.Error(err.Error())
	}

	writer := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(
		writer,
		"\tIMAGE\tDEPLOYMENT\tVERSION\tBUILT\tSTATUS",
	)

	for _, deployment := range deployments {
		var status []string

		switch {
		case deployment.Staged:
			status = append(status, "staged")
		case deployment.Pending:
			status = append(status, "pending")
		case deployment.Rollback:
			status = append(status, "rollback")
		case deployment.Pinned:
			status = append(status, "pinned")
		case deployment.Booted:
			status = append(status, "booted")
		}

		release := deployment.OSRelease()

		fmt.Fprintf(
			writer, "%2d\t%s\t%s\t%s\t%s\t%s\n",
			deployment.Index,
			release["IMAGE"],
			deployment.Checksum[0:11],
			release["VERSION_ID"],
			deployment.Created(),
			strings.Join(status, " "),
		)
	}

	_ = writer.Flush()
}

func (m *Manager) GetDeployments() ([]Deployment, error) {
	//nolint:gosec
	cmd := exec.Command(
		"ostree",
		"admin",
		"status",
		"--sysroot="+m.SysRoot,
		"--json",
	)

	out, err := cmd.Output()
	if err != nil {
		return []Deployment{}, err
	}

	var w struct {
		Deployments []Deployment `json:"deployments"`
	}

	err = json.Unmarshal(out, &w)
	if err != nil || len(w.Deployments) == 0 {
		return []Deployment{}, errors.New("no deployments found")
	}

	return w.Deployments, nil
}

func (m *Manager) SwitchDeployment(index int) error {
	//nolint:gosec
	_, err := exec.Command(
		"ostree",
		"admin",
		"set-default",
		strconv.Itoa(index),
	).Output()

	return err
}
