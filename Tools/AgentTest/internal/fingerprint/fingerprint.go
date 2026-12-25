// Package fingerprint computes content fingerprints of subject agents and
// tests, so that a saved suite can be compared with the current state.
package fingerprint

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"hash"

	"mosaic-agent-test/internal/domain"
)

// Options configures a Fingerprinter.
type Options struct {
	// Deployer returns the deployer for a harness and catalogue folder.
	Deployer func(harnessID, catalogFolder string) (domain.AgentDeployer, error)
	// ScratchRoot is where temporary files may be written.
	ScratchRoot string
}

// Fingerprinter computes fingerprints. Fingerprints are opaque text.
type Fingerprinter struct {
	options Options
}

// New returns a Fingerprinter.
func New(o Options) *Fingerprinter {
	return &Fingerprinter{options: o}
}

// digest accumulates named contents into one fingerprint. Names must not
// contain file locations, so that a moved catalogue or suite stays unchanged.
type digest struct {
	sum hash.Hash
}

func newDigest() digest {
	return digest{sum: sha256.New()}
}

// add appends one entry; the lengths keep neighbouring entries apart.
func (d digest) add(name string, content []byte) {
	fmt.Fprintf(d.sum, "%d:%s%d:", len(name), name, len(content))
	d.sum.Write(content)
}

func (d digest) String() string {
	return hex.EncodeToString(d.sum.Sum(nil))
}
