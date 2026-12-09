package util

import (
	"crypto/rand"
	"math/big"
)

// GenerateRandomID generates a random 5-character alphanumeric ID.
// Used for creating unique branch names in PR workflows.
//
// crypto/rand rather than math/rand, and not only because gosec says so: the previous
// version seeded math/rand from time.Now().UnixNano(), so two branch creations in the same
// nanosecond window produced the same ID, and the sequence was predictable from the time
// of the request. Branch names are not a secret, but a collision means one PR's commits
// land on another's branch.
func GenerateRandomID() string {
	const charset = "abcdefghijklmnopqrstuvwxyz0123456789"
	const length = 5

	result := make([]byte, length)
	for i := range result {
		// rand.Int only fails if the system entropy source does, which is not a condition
		// this process can meaningfully continue through.
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(charset))))
		if err != nil {
			panic("crypto/rand unavailable: " + err.Error())
		}
		result[i] = charset[n.Int64()]
	}
	return string(result)
}
