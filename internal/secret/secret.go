// Package secret keeps the ActaTempus API key in the Windows Credential
// Manager, so it is in no file of the program and in no backup of its folder.
package secret

import (
	"errors"

	"github.com/danieljoos/wincred"
)

// target is the name of the credential; the uninstaller deletes it by this name.
var target = "ActaTempusDVR/api-key"

// Store is the key of the signed-in Windows user.
type Store struct{}

// Get returns the key, or "" when none is stored.
func (Store) Get() (string, error) {
	c, err := wincred.GetGenericCredential(target)
	if errors.Is(err, wincred.ErrElementNotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return string(c.CredentialBlob), nil
}

// Set stores the key.
func (Store) Set(key string) error {
	c := wincred.NewGenericCredential(target)
	c.UserName = "ActaTempus"
	c.CredentialBlob = []byte(key)
	c.Persist = wincred.PersistLocalMachine
	return c.Write()
}

// Delete removes the key.
func (Store) Delete() error {
	c, err := wincred.GetGenericCredential(target)
	if errors.Is(err, wincred.ErrElementNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	return c.Delete()
}
