package alerts

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"strings"
)

const Push = "push"

const recordSize = 4096

var errKeys = errors.New("the phone's keys are not valid")

func pushKeys(p256dh, secret string) (*ecdh.PublicKey, []byte, error) {
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(p256dh, "="))
	if err != nil {
		return nil, nil, errKeys
	}
	key, err := ecdh.P256().NewPublicKey(raw)
	if err != nil {
		return nil, nil, errKeys
	}
	auth, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(secret, "="))
	if err != nil || len(auth) != 16 {
		return nil, nil, errKeys
	}
	return key, auth, nil
}

func CheckPushKeys(p256dh, secret string) error {
	_, _, err := pushKeys(p256dh, secret)
	return err
}

func encrypt(plain []byte, p256dh, secret string) ([]byte, error) {
	to, auth, err := pushKeys(p256dh, secret)
	if err != nil {
		return nil, err
	}
	from, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	salt := make([]byte, 16)
	_, _ = rand.Read(salt)
	return seal(plain, to, from, auth, salt)
}

func seal(plain []byte, to *ecdh.PublicKey, from *ecdh.PrivateKey, auth, salt []byte) ([]byte, error) {
	shared, err := from.ECDH(to)
	if err != nil {
		return nil, err
	}
	public := from.PublicKey().Bytes()
	ikm, err := hkdf.Key(sha256.New, shared, auth, "WebPush: info\x00"+string(to.Bytes())+string(public), 32)
	if err != nil {
		return nil, err
	}
	key, err := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return nil, err
	}
	nonce, err := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	out := binary.BigEndian.AppendUint32(append([]byte{}, salt...), recordSize)
	out = append(append(out, byte(len(public))), public...)
	return gcm.Seal(out, nonce, append(append([]byte{}, plain...), 2), nil), nil
}
