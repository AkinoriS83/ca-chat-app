// Package secrethash は、認証に用いる秘密を、保管する値に計算し、照合する(出力側のアダプター。AUTH-18、ADR-0009)。
// import してよいのは、出力ポート、ドメイン、golang.org/x/crypto/argon2 である。
package secrethash
