// Package secrethash は、認証に用いる秘密を、保管する値に計算し、照合する(出力側のアダプター。AUTH-18、ADR-0009)。
// import してよいのは、出力ポート、ドメイン、golang.org/x/crypto/argon2 である。
//
// エラーの文面に、秘密と、保管する値を含めない(CMN-04)。
package secrethash

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/crypto/argon2"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

// 新しく計算する値の条件(ADR-0009「決定」の「計算の条件」)。資料の最小の構成より、小さくしない。
const (
	memoryKiB  = 19 * 1024
	iterations = 2
	threads    = 1
	saltBytes  = 16
	keyBytes   = 32
)

// maxConcurrent は、同時に行う計算の数の上限。1回の計算が、19 MiB のメモリを使うため、合わせて、76 MiB に収まる。
const maxConcurrent = 4

// errStoredUnreadable は、保管した値を、読めない。処理の失敗になる。
var errStoredUnreadable = errors.New("secrethash: 保管した値の形が、正しくない")

// encoding は、ソルトと、計算した値の表し方。パディングのない Base64 である。
var encoding = base64.RawStdEncoding.Strict()

// Hasher は、outport.SecretHasher を、Argon2id で実装する。
type Hasher struct {
	// slots は、行っている計算の数だけ、埋まる。
	slots chan struct{}
}

var _ outport.SecretHasher = (*Hasher)(nil)

// New は、Hasher を作る。
func New() *Hasher { return &Hasher{slots: make(chan struct{}, maxConcurrent)} }

// hashed は、保管する値の中身。
type hashed struct {
	memory, time uint32
	threads      uint8
	salt, key    []byte
}

// Hash は、新しいソルトで、保管する値を計算する。
func (h *Hasher) Hash(ctx context.Context, secret domain.Secret) (domain.StoredSecret, error) {
	v := hashed{memory: memoryKiB, time: iterations, threads: threads, salt: make([]byte, saltBytes)}
	if _, err := rand.Read(v.salt); err != nil {
		return domain.StoredSecret{}, fmt.Errorf("secrethash: ソルトを作れなかった: %w", err)
	}
	key, err := h.compute(ctx, secret.Reveal(), v, keyBytes)
	if err != nil {
		return domain.StoredSecret{}, err
	}
	v.key = key
	return domain.RestoreStoredSecret(v.encode()), nil
}

// Verify は、stored が持つ条件で計算して、比べる。stored が、ゼロ値の場合も、Hash と同じ条件の計算を、1回行う。
func (h *Hasher) Verify(ctx context.Context, stored domain.StoredSecret, secret string) (bool, error) {
	if stored == (domain.StoredSecret{}) {
		absent := hashed{memory: memoryKiB, time: iterations, threads: threads, salt: make([]byte, saltBytes)}
		_, err := h.compute(ctx, secret, absent, keyBytes)
		return false, err
	}
	v, err := decode(stored.String())
	if err != nil {
		return false, err
	}
	key, err := h.compute(ctx, secret, v, uint32(len(v.key)))
	if err != nil {
		return false, err
	}
	// 比較にかかる時間が、値の内容に依らない手段を使う。
	return subtle.ConstantTimeCompare(key, v.key) == 1, nil
}

// compute は、空きを待ってから、計算する。待つ間に、ctx が終われば、計算せずに、エラーを返す。
func (h *Hasher) compute(ctx context.Context, secret string, v hashed, size uint32) ([]byte, error) {
	select {
	case h.slots <- struct{}{}:
		defer func() { <-h.slots }()
	case <-ctx.Done():
		return nil, fmt.Errorf("secrethash: 計算の空きを待つ間に、終わった: %w", ctx.Err())
	}
	return argon2.IDKey([]byte(secret), v.salt, v.time, v.memory, v.threads, size), nil
}

// encode は、方式の名前、計算の条件、ソルト、計算した値を、1つの文字列にまとめる。
func (v hashed) encode() string {
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, v.memory, v.time, v.threads,
		encoding.EncodeToString(v.salt), encoding.EncodeToString(v.key))
}

// decode は、encode が作った文字列を読む。
func decode(stored string) (hashed, error) {
	parts := strings.Split(stored, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" || parts[2] != "v="+strconv.Itoa(argon2.Version) {
		return hashed{}, errStoredUnreadable
	}
	params := strings.Split(parts[3], ",")
	if len(params) != 3 {
		return hashed{}, errStoredUnreadable
	}
	memory, okM := parseParam(params[0], "m=", 32)
	time, okT := parseParam(params[1], "t=", 32)
	threads, okP := parseParam(params[2], "p=", 8)
	salt, errS := encoding.DecodeString(parts[4])
	key, errK := encoding.DecodeString(parts[5])
	if !okM || !okT || !okP || errS != nil || errK != nil || len(salt) == 0 || len(key) == 0 {
		return hashed{}, errStoredUnreadable
	}
	return hashed{memory: uint32(memory), time: uint32(time), threads: uint8(threads), salt: salt, key: key}, nil
}

// parseParam は、「<名前>=<値>」の、1 以上の値を読む。
func parseParam(s, prefix string, bits int) (uint64, bool) {
	digits, found := strings.CutPrefix(s, prefix)
	if !found {
		return 0, false
	}
	n, err := strconv.ParseUint(digits, 10, bits)
	return n, err == nil && n >= 1
}
