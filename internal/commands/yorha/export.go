//go:build !thin

// SPDX-License-Identifier: BSD-2-Clause
//
// Copyright (c) Lewis Cook <hi@lcook.net>

package cmd

import (
	"os"

	"github.com/spf13/cobra"

	log "github.com/lcook/yorha/internal/logger"
	"github.com/lcook/yorha/internal/podman"
	"github.com/lcook/yorha/internal/util"
)

var exportCmd = &cobra.Command{
	Use:   "export",
	Short: "Export a local container image to a tar archive",
	Run: func(cmd *cobra.Command, args []string) {
		podman, err := podman.NewClient(podman.RootlessContext)
		if err != nil {
			log.Error(err.Error())
		}

		if !podman.HasLocalImage(image) {
			log.Errorf(
				"Container image '%s' not found in local storage",
				image,
			)
		}

		handle, err := util.GetFileDescriptor(output)
		if err != nil {
			log.Error(err.Error())
		}

		defer func() {
			if handle != os.Stdout {
				_ = handle.Close()
			}
		}()

		err = podman.ExportContainer(image, handle)
		if err != nil {
			log.Error(err.Error())
		}
	},
}

func init() {
	exportCmd.Flags().
		StringVarP(&image, "image", "i", "", "Image name")
	exportCmd.Flags().StringVarP(&output, "output", "o", "", "Output")

	_ = exportCmd.MarkFlagRequired("image")
	_ = exportCmd.MarkFlagRequired("output")

	rootCmd.AddCommand(exportCmd)
}
