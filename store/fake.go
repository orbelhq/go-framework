package store

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"
	"strings"
	"time"
)

var (
	firstNames = []string{
		"Ada", "Alan", "Amina", "Grace", "Hassan", "Ines", "Kofi", "Linus", "Mei", "Noor", "Omar", "Sofia",
	}
	lastNames = []string{"Diallo", "Hopper", "Kim", "Lovelace", "Martin", "Mensah", "Nguyen", "Silva", "Tanaka", "Turing"}
	words     = []string{
		"alpha", "blue", "cloud", "delta", "east", "field", "green", "harbor", "island", "light",
		"north", "ocean", "paper", "river", "stone", "tower", "valley", "wind",
	}
)

// Fake makes plausible values for seeds. It always makes the same values in the same order, so a seeded
// database is the same on every machine.
type Fake struct {
	counter uint64
}

// intN is a number from 0 to n-1, from the SHA-256 of a counter: the same sequence every time.
func (f *Fake) intN(n int) int {
	f.counter++

	var block [8]byte

	binary.BigEndian.PutUint64(block[:], f.counter)
	sum := sha256.Sum256(block[:])
	value := binary.BigEndian.Uint64(sum[:8]) % math.MaxInt32

	return int(value) % max(n, 1)
}

// Name is a first and a last name: "Grace Hopper".
func (f *Fake) Name() string {
	return Pick(f, firstNames) + " " + Pick(f, lastNames)
}

// Email is an address at example.com: "ada.42@example.com".
func (f *Fake) Email() string {
	return fmt.Sprintf("%s.%d@example.com", strings.ToLower(Pick(f, firstNames)), f.Number(1, 9999))
}

// Word is a lowercase word: "river".
func (f *Fake) Word() string {
	return Pick(f, words)
}

// Sentence is a sentence of n words: "Blue river stone.".
func (f *Fake) Sentence(n int) string {
	list := make([]string, max(1, n))

	for i := range list {
		list[i] = f.Word()
	}

	sentence := strings.Join(list, " ")

	return strings.ToUpper(sentence[:1]) + sentence[1:] + "."
}

// Number is an integer between minimum and maximum, both included.
func (f *Fake) Number(minimum, maximum int) int {
	return minimum + f.intN(maximum-minimum+1)
}

// Bool is true or false.
func (f *Fake) Bool() bool {
	return f.intN(2) == 1
}

// Date is a day of 2026: "2026-03-14".
func (f *Fake) Date() string {
	return time.Date(2026, 1, 1+f.Number(0, 364), 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
}

// Pick is one of the values: store.Pick(fake, []string{"draft", "published"}); the zero value when there is none.
func Pick[T any](f *Fake, values []T) T {
	if len(values) == 0 {
		var zero T

		return zero
	}

	return values[f.intN(len(values))]
}
