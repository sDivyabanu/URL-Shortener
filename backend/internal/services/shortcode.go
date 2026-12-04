package services

import (
	"crypto/rand"
	"math/big"
)

const base62 = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"

// CodeGenerator produces candidate short codes.
type CodeGenerator interface {
	Generate(length int) (string, error)
}

// RandomCodeGenerator draws codes uniformly from base62 using crypto/rand.
//
// With 7 characters there are 62^7 ≈ 3.5 trillion codes, so collisions are
// rare; they are still handled by retrying on the database unique constraint.
// Random codes do not reveal how many links exist (unlike sequential IDs).
type RandomCodeGenerator struct{}

// Generate returns a random base62 string of the given length.
func (RandomCodeGenerator) Generate(length int) (string, error) {
	max := big.NewInt(int64(len(base62)))
	b := make([]byte, length)
	for i := range b {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		b[i] = base62[n.Int64()]
	}
	return string(b), nil
}
