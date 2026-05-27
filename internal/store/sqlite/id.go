package sqlite

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
)

func newID(prefix string) (string, error) {
	var bytes [16]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		return "", fmt.Errorf("generate sqlite id: %w", err)
	}
	return prefix + "_" + hex.EncodeToString(bytes[:]), nil
}
