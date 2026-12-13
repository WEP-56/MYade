// Package phone pairs an explicitly approved Android client with this computer.
// Replies and one-off decisions require separate per-device desktop grants.
// The desktop is the sole authority for issuing and forgetting credentials.
package phone

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"errors"
	"math/big"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"time"
)

type persisted struct {
	Schema                  int
	Certificate, PrivateKey []byte
	Address                 netip.Addr
	Devices                 []record
}

type record struct {
	Access
	generation uint64
	ID, Name   string
	Paired     time.Time
	// Base64url SHA-256, never the bearer credential. Empty for history-only rows.
	Trust   string `json:",omitempty"`
	session string
	seen    time.Time
}

func (p *persisted) identity() (tls.Certificate, error) {
	if len(p.Certificate) == 0 && len(p.PrivateKey) == 0 {
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return tls.Certificate{}, err
		}
		now := time.Now()
		serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
		if err != nil {
			return tls.Certificate{}, err
		}
		template := &x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: "MYade LAN"}, NotBefore: now.Add(-24 * time.Hour), NotAfter: now.AddDate(10, 0, 0), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
		cert, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
		if err != nil {
			return tls.Certificate{}, err
		}
		secret, err := x509.MarshalECPrivateKey(key)
		if err != nil {
			return tls.Certificate{}, err
		}
		p.Certificate, p.PrivateKey = cert, secret
	}
	key, err := x509.ParseECPrivateKey(p.PrivateKey)
	if err != nil {
		return tls.Certificate{}, err
	}
	leaf, err := x509.ParseCertificate(p.Certificate)
	if err != nil || !key.PublicKey.Equal(leaf.PublicKey) {
		return tls.Certificate{}, errors.New("无效的连接凭据")
	}
	return tls.Certificate{Certificate: [][]byte{p.Certificate}, PrivateKey: key, Leaf: leaf}, nil
}

func load(path string) (persisted, error) {
	p := persisted{Schema: 1}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return p, nil
	}
	if err != nil || len(b) == 0 || len(b) > 1<<20 {
		return persisted{}, errors.New("无法读取设备记录")
	}
	b, err = unseal(b)
	if err != nil || json.Unmarshal(b, &p) != nil || p.Schema != 1 || len(p.Devices) > 100 || len(p.PrivateKey) == 0 || len(p.Certificate) == 0 {
		return persisted{}, errors.New("无法读取设备记录，原文件未改动")
	}
	if _, err := p.identity(); err != nil {
		return persisted{}, err
	}
	return p, nil
}

func (s *Service) saveLocked() error {
	state := s.data
	state.Devices = slices.Clone(state.Devices)
	for i := range state.Devices {
		if state.Devices[i].Trust == "" {
			state.Devices[i].Access = Access{}
		}
	}
	b, err := json.Marshal(&state)
	if err != nil {
		return err
	}
	b, err = seal(b)
	if err != nil {
		return err
	}
	dir := filepath.Dir(s.path)
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".phone-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(b); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), s.path)
}
