package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
)

// ErrContactInvalid は、連絡先の形式が、正しくない(AUTH-04)。文面に、入力の値を含めない(CMN-04)。
var ErrContactInvalid = errors.New("domain: 連絡先の形式が、正しくない")

// 連絡先の長さの上限(AUTH-04)。
const (
	maxContactLength      = 254
	maxContactLocalLength = 64
	maxContactLabelLength = 63
)

// contactLocalSymbols は、「@」の前の部分に使える、英小文字と数字のほかの文字(AUTH-04 の条件 3)。
const contactLocalSymbols = ".!#$%&'*+-/=?^_`{|}~"

// Contact は、検証を通った連絡先。英大文字を、小文字に揃えた後の値を持つ。値を比べられる(==)。
type Contact struct {
	value string
}

// NewContact は、英大文字を、小文字に揃えてから、検証する(AUTH-04)。
func NewContact(raw string) (Contact, error) {
	value := NormalizeContact(raw)
	// 使える文字は、ASCII だけであるため、バイトの数が、長さになる。ほかの文字を含む値は、長さに依らず、拒否する。
	if len(value) > maxContactLength {
		return Contact{}, ErrContactInvalid
	}
	local, host, found := strings.Cut(value, "@")
	if !found || !isContactLocal(local) || !isContactHost(host) {
		return Contact{}, ErrContactInvalid
	}
	return Contact{value: value}, nil
}

// RestoreContact は、保管した値から、連絡先を再現する。検証を、やり直さない。
//
// 保管からの再現に限って使う。
func RestoreContact(stored string) Contact { return Contact{value: stored} }

// String は、連絡先を、文字列で返す。
func (c Contact) String() string { return c.value }

// NormalizeContact は、英大文字(U+0041〜U+005A)を、小文字に揃える。検証しない。ほかの文字は、変えない。
//
// 検証を通らない値も、連続した失敗を数える単位になる(AUTH-21)ため、検証と分けている。
func NormalizeContact(raw string) string {
	b := []byte(raw)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + ('a' - 'A')
		}
	}
	return string(b)
}

// ContactDigest は、揃えた後の連絡先から、数える単位を表す、決まった長さの値を計算する。
//
// 計数の記録に、連絡先そのものを、保たないためである(PRV-1)。検証を通らない値も、受け付ける。
func ContactDigest(normalized string) string {
	sum := sha256.Sum256([]byte(normalized))
	return hex.EncodeToString(sum[:])
}

// isContactLocal は、「@」の前の部分の条件(AUTH-04 の条件 3)を満たすかを返す。「.」の位置は、限らない。
func isContactLocal(local string) bool {
	if len(local) < 1 || len(local) > maxContactLocalLength {
		return false
	}
	for i := 0; i < len(local); i++ {
		if c := local[i]; !isLowerOrDigit(c) && strings.IndexByte(contactLocalSymbols, c) < 0 {
			return false
		}
	}
	return true
}

// isContactHost は、「@」の後の部分の条件(AUTH-04 の条件 4)を満たすかを返す。「@」は、使えない文字として、拒否する(条件 2)。
func isContactHost(host string) bool {
	labels := strings.Split(host, ".")
	if len(labels) < 2 {
		return false
	}
	for _, label := range labels {
		if len(label) < 1 || len(label) > maxContactLabelLength || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for i := 0; i < len(label); i++ {
			if c := label[i]; !isLowerOrDigit(c) && c != '-' {
				return false
			}
		}
	}
	return true
}

// isLowerOrDigit は、英小文字(U+0061〜U+007A)か、数字(U+0030〜U+0039)であるかを返す。
func isLowerOrDigit(c byte) bool { return c >= 'a' && c <= 'z' || c >= '0' && c <= '9' }
