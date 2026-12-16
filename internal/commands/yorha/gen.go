//go:build !thin

// SPDX-License-Identifier: BSD-2-Clause
//
// Copyright (c) Lewis Cook <hi@lcook.net>

package cmd

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/lcook/yorha/internal/config"
	log "github.com/lcook/yorha/internal/logger"
	"github.com/lcook/yorha/internal/util"
)

var (
	configfile string
	configdir  string
	list       bool

	genCmd = &cobra.Command{
		Use:   "gen",
		Short: "Generate a Podman Containerfile from YAML configuration",
		Run: func(cmd *cobra.Command, args []string) {
			if list && configdir != "" {
				_, err := os.ReadDir(configdir)
				if err != nil {
					log.Error(err.Error())
				}

				configs := make(map[string]config.Container)

				_ = filepath.Walk(
					configdir,
					func(path string, info fs.FileInfo, err error) error {
						if err != nil {
							log.Error(err.Error())
						}

						if info.IsDir() {
							return nil
						}

						c, err := config.FromFile[config.Container](
							path,
						)
						if err != nil {
							log.Error(err.Error())
						}

						configs[info.Name()] = c

						return nil
					},
				)

				if len(configs) == 0 {
					log.Errorf(
						"No valid configurations found in %s",
						configdir,
					)
				}

				writer := tabwriter.NewWriter(
					os.Stdout,
					0,
					0,
					2,
					' ',
					0,
				)
				fmt.Fprintln(
					writer,
					"Configuration\tImage\tDepends\tComment",
				)

				for file, container := range configs {
					fmt.Fprintf(
						writer, "%s\t%s\t%s\t%s\n",
						file,
						container.Image,
						container.Depends,
						container.Comment,
					)
				}

				_ = writer.Flush()
			}

			if configdir != "" {
				configfile = filepath.Join(configdir, configfile)
			}

			config, err := config.FromFile[config.Container](
				configfile,
			)
			if err != nil {
				log.Error(err.Error())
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

			err = util.GenerateContainerfile(handle, config)
			if err != nil {
				log.Error(err.Error())
			}
		},
	}
)

func init() {
	genCmd.Flags().
		StringVarP(&configfile, "config", "c", "", "Path to configuration file")
	genCmd.Flags().
		StringVarP(&output, "output", "o", "", "Output Containerfile")
	genCmd.Flags().
		BoolVarP(&list, "list", "l", false, "List found configuration files")
	genCmd.Flags().
		StringVarP(&configdir, "dir", "d", "", "Directory containing configuration files")

	rootCmd.AddCommand(genCmd)
}
