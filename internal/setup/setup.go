// SPDX-License-Identifier: Apache-2.0

// Package setup writes the files of a new installation with Docker Compose.
package setup

import (
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
)

// The files that Write makes.
const (
	EnvFile     = ".env"
	ComposeFile = "compose.yaml"
)

//go:embed compose.yaml
var compose string

// placeholder is the image of the server in the embedded file.
const placeholder = "ghcr.io/sonphfs/excubitorhq:v0.0.0"

// ErrEnvMissing means that somebody has set up the directory before and its
// secrets are gone. New ones would not fit the database.
var ErrEnvMissing = errors.New(ComposeFile + " exists, but " + EnvFile + " does not")

const env = `# Secrets and settings of this Excubitor installation, written by "excubitor
# init" on this machine only. Put a value with a $ or a # into single quotes.

# Encrypts the secrets in the database. KEEP A COPY of it in a safe place, apart
# from the backups of the database: without it nobody can read those secrets.
EXCUBITOR_MASTER_KEY=%s

# Alert sources send this token.
EXCUBITOR_INGEST_TOKEN=%s

# Password of the database. It is set when the database is created, and
# changing it here later does not change it there.
POSTGRES_PASSWORD=%s

# Fill in these two. @BotFather makes a bot and its token. The chat gets the
# alerts that have no escalation policy.
EXCUBITOR_TELEGRAM_BOT_TOKEN=%s
EXCUBITOR_TELEGRAM_CHAT_ID=%s

# Where this machine listens. The server speaks plain HTTP, so put a proxy with
# TLS in front of it before other machines reach it.
PUBLISH_INGEST=127.0.0.1:8080
PUBLISH_API=127.0.0.1:8082

# Every other setting of the server can go here too:
# https://github.com/sonphfs/excubitorhq/blob/main/docs/running.md#settings
`

// Options are the parts of the files that Write does not make up.
type Options struct {
	Image            string // of the server
	TelegramBotToken string // may be empty
	TelegramChatID   string // may be empty
}

// Write creates the files that are missing in the directory and returns their
// names. It never changes a file that exists.
func Write(dir string, o Options) (written []string, err error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	hasEnv, err := exists(root, EnvFile)
	if err != nil {
		return nil, err
	}
	hasCompose, err := exists(root, ComposeFile)
	if err != nil {
		return nil, err
	}

	if hasCompose && !hasEnv {
		return nil, ErrEnvMissing
	}
	// The secrets first: if the second file fails, another run adds it.
	if !hasEnv {
		text := fmt.Sprintf(env, random(), random(), random(), o.TelegramBotToken, o.TelegramChatID)
		if err := create(root, EnvFile, text, 0o600); err != nil {
			return nil, err
		}
		written = append(written, EnvFile)
	}
	if !hasCompose {
		text := strings.ReplaceAll(compose, placeholder, o.Image)
		if err := create(root, ComposeFile, text, 0o644); err != nil {
			return written, err
		}
		written = append(written, ComposeFile)
	}
	return written, nil
}

func exists(root *os.Root, name string) (bool, error) {
	_, err := root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// create leaves no half-written file behind.
func create(root *os.Root, name, text string, mode fs.FileMode) (err error) {
	file, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = root.Remove(name)
		}
	}()
	if _, err := file.WriteString(text); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return err
	}
	return file.Close()
}

// random returns 32 random bytes in hexadecimal, the form of a master key
// (docs/running.md) and more than enough for a password.
func random() string {
	bytes := make([]byte, 32)
	_, _ = rand.Read(bytes) // never fails: it ends the program instead
	return hex.EncodeToString(bytes)
}
