// Package cuid generates collision-resistant, non-sequential IDs in the cuid2 format:
// 24 lowercase base-36 characters, always starting with a letter.
package cuid

import (
	"crypto/rand"
	"crypto/sha3"
	"math/big"
	"os"
	"strconv"
	"sync/atomic"
	"time"
)

// Length is the size of every ID.
const Length = 24

var (
	counter     atomic.Uint64
	fingerprint = func() string {
		host, _ := os.Hostname()
		return host + strconv.Itoa(os.Getpid()) + randomString(32)
	}()
)

func init() {
	var b [4]byte
	rand.Read(b[:])
	counter.Store(uint64(b[0])<<24 | uint64(b[1])<<16 | uint64(b[2])<<8 | uint64(b[3]))
}

func randomString(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return new(big.Int).SetBytes(b).Text(36)
}

// New returns a new ID.
func New() string {
	var first [1]byte
	rand.Read(first[:])
	letter := string(rune('a' + int(first[0])%26))
	input := strconv.FormatInt(time.Now().UnixNano(), 36) + randomString(Length) +
		strconv.FormatUint(counter.Add(1), 36) + fingerprint
	sum := sha3.Sum512([]byte(input))
	hash := new(big.Int).SetBytes(sum[:]).Text(36)
	return letter + hash[1:Length]
}

// Valid reports whether s has the shape of an ID (used to reject bad URLs early).
func Valid(s string) bool {
	if len(s) != Length || s[0] < 'a' || s[0] > 'z' {
		return false
	}
	for i := 1; i < len(s); i++ {
		c := s[i]
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') {
			return false
		}
	}
	return true
}
