// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"regexp"
	"strings"

	"github.com/sonphfs/excubitorhq/internal/app/config"
	"github.com/sonphfs/excubitorhq/internal/setup"
	"github.com/sonphfs/excubitorhq/internal/version"
)

const imageRepository = "ghcr.io/sonphfs/excubitorhq"

var releaseVersion = regexp.MustCompile(`^v\d+\.\d+\.\d+(-(rc|rehearsal)\.\d+)?$`)

// runInit writes the files of an installation with Docker Compose.
func runInit(args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("excubitor init", flag.ContinueOnError)
	flags.SetOutput(stderr)
	dir := flags.String("dir", ".", "`directory` for the files")
	image := ""
	if releaseVersion.MatchString(version.Version) {
		image = imageRepository + ":" + version.Version
	}
	flags.StringVar(&image, "image", image, "container `image` of the server")
	flags.Usage = func() {
		fmt.Fprintf(stderr, "Usage: excubitor init [flags]\n\n"+
			"Writes %s, with a new encryption key and random passwords, and\n"+
			"%s. A file that exists stays as it is. Then \"docker compose up\"\n"+
			"starts the server.\n\nFlags:\n", setup.EnvFile, setup.ComposeFile)
		flags.PrintDefaults()
		fmt.Fprintf(stderr, "\nEnvironment variables that go into %s, if set:\n  %s\n  %s\n",
			setup.EnvFile, config.TelegramBotToken, config.TelegramChatID)
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitOK
		}
		return exitUsage
	}
	if flags.NArg() > 0 {
		fmt.Fprintf(stderr, "excubitor init: unexpected argument %q\n", flags.Arg(0))
		return exitUsage
	}
	if image == "" {
		fmt.Fprintf(stderr, "excubitor init: %s is not a release, so there is no image for it. Name one with -image\n", version.Version)
		return exitUsage
	}
	options := setup.Options{Image: image, TelegramBotToken: getenv(config.TelegramBotToken), TelegramChatID: getenv(config.TelegramChatID)}
	for _, value := range []string{options.Image, options.TelegramBotToken, options.TelegramChatID} {
		// Each one becomes part of a line of a file.
		if strings.ContainsAny(value, " \t\r\n'\"#$\\") {
			fmt.Fprintln(stderr, "excubitor init: the image, the token of the bot and the chat must not contain spaces, quotes, #, $ or \\")
			return exitUsage
		}
	}

	written, err := setup.Write(*dir, options)
	for _, name := range written {
		fmt.Fprintf(stdout, "Wrote %s\n", name)
	}
	switch {
	case errors.Is(err, setup.ErrEnvMissing):
		fmt.Fprintf(stderr, "excubitor init: %v.\n"+
			"New secrets would not fit the database of this installation. Put the file back,\n"+
			"or, if there is no database yet, delete %s and try again.\n", err, setup.ComposeFile)
		return exitFailure
	case err != nil:
		fmt.Fprintf(stderr, "excubitor init: %v\n", err)
		if errors.Is(err, fs.ErrPermission) {
			fmt.Fprintln(stderr, "In a container, mount a directory at /work and run as the user who owns it.")
		}
		return exitFailure
	case len(written) == 0:
		fmt.Fprintf(stdout, "%s and %s exist. Nothing changed.\n", setup.EnvFile, setup.ComposeFile)
		return exitOK
	}
	next := "Next:\n"
	if options.TelegramBotToken == "" || options.TelegramChatID == "" {
		next += "  Fill in the lines EXCUBITOR_TELEGRAM_... in " + setup.EnvFile + "\n"
	}
	fmt.Fprint(stdout, next+
		"  docker compose up --detach --wait\n"+
		"Keep a copy of EXCUBITOR_MASTER_KEY in a safe place, apart from the backups of\n"+
		"the database.\n")
	return exitOK
}
